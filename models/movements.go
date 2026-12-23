package models

import (
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"hook-repair/db"
)

// Tipos de movimiento (se guardan como texto).
const (
	MovementEntry      = "Entry"
	MovementExit       = "Exit"
	MovementAdjustment = "Adjustment"
)

// Movement — tabla inventory_movements (con el nombre del producto).
type Movement struct {
	ID            string    `json:"id"`
	ProductID     string    `json:"productId"`
	ProductName   string    `json:"productName"`
	Type          string    `json:"type"`
	Quantity      int       `json:"quantity"`
	PreviousStock int       `json:"previousStock"`
	CurrentStock  int       `json:"currentStock"`
	Reason        *string   `json:"reason"`
	CreatedBy     string    `json:"createdBy"` // nombre; vacío en los anteriores a la bitácora
	CreatedAtUtc  time.Time `json:"createdAtUtc"`
}

// MovementRequest — nuevo movimiento manual.
type MovementRequest struct {
	ProductID string  `json:"productId"`
	Type      string  `json:"type"`
	Quantity  int     `json:"quantity"`
	Reason    *string `json:"reason"`
	// Serials — IMEI de las piezas que entran o salen; obligatorio en productos
	// serializados, uno por pieza (KAN-137).
	Serials []string `json:"serials"`
}

// canonicalMovementType acepta "Entry"/"entry"/0, etc.
func canonicalMovementType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "entry", "0", "entrada":
		return MovementEntry
	case "exit", "1", "salida":
		return MovementExit
	case "adjustment", "2", "ajuste":
		return MovementAdjustment
	}
	return ""
}

const movementColumns = `mv.id, mv.product_id, COALESCE(p.name, ''), mv.type, mv.quantity,
	       mv.previous_stock, mv.current_stock, mv.reason, COALESCE(cu.name, ''), mv.created_at`
const movementTable = "inventory_movements mv"
const movementJoin = " LEFT JOIN products p ON p.id = mv.product_id LEFT JOIN users cu ON cu.id = mv.created_by"
const movementFrom = movementTable + movementJoin
const movementSelect = "SELECT " + movementColumns + " FROM " + movementFrom

func scanMovement(sc interface{ Scan(...any) error }) (*Movement, error) {
	var m Movement
	var reason sql.NullString
	if err := sc.Scan(&m.ID, &m.ProductID, &m.ProductName, &m.Type, &m.Quantity, &m.PreviousStock, &m.CurrentStock, &reason, &m.CreatedBy, &m.CreatedAtUtc); err != nil {
		return nil, err
	}
	m.Reason = nullStr(reason)
	m.CreatedAtUtc = m.CreatedAtUtc.UTC()
	return &m, nil
}

func GetMovements(orgID, productID string, opts ListOptions) (Page[Movement], error) {
	const typeLabel = "CASE mv.type WHEN 'Entry' THEN 'Entrada' WHEN 'Exit' THEN 'Salida' WHEN 'Adjustment' THEN 'Ajuste' ELSE mv.type END"
	where := "mv.organization_id = ?"
	args := []any{orgID}
	from := movementFrom
	if productID != "" {
		where += " AND mv.product_id = ?"
		args = append(args, productID)
	} else if opts.Query == "" && (opts.Sort == "" || opts.Sort == "-date" || opts.Sort == "date") {
		// Este índice conserva el orden por fecha e ID al leer la página.
		from = movementTable + " FORCE INDEX (idx_inventory_movements_list_date)" + movementJoin
	}
	return readPage(opts, listSource{
		columns: movementColumns, from: from, countFrom: movementTable,
		where:  where,
		search: likeColumns("p.name", "mv.type", typeLabel, "mv.reason", "cu.name", "DATE_FORMAT(mv.created_at, '%d/%m/%Y')", "DATE_FORMAT(mv.created_at, '%Y-%m-%d')"),
		sorts: map[string]string{
			"id": "mv.id", "product": "COALESCE(p.name, '')", "quantity": "mv.quantity", "type": typeLabel,
			"previousStock": "mv.previous_stock", "currentStock": "mv.current_stock", "date": "mv.created_at", "createdBy": "COALESCE(cu.name, '')",
		},
		defaultSort: "-date", id: "mv.id",
	}, scanMovement, args...)
}

// GetMovement por id.
func GetMovement(orgID, id string) (*Movement, error) {
	m, err := scanMovement(db.DB.QueryRow(movementSelect+` WHERE mv.organization_id = ? AND mv.id = ?`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// stockMovement — fila nueva de inventory_movements.
type stockMovement struct {
	orgID, productID, userID, kind string
	quantity, previous, current    int
	reason                         any
	at                             time.Time
}

func insertMovement(tx *sql.Tx, m stockMovement) (string, error) {
	return insert(tx, `INSERT INTO inventory_movements
		(organization_id, product_id, type, quantity, previous_stock, current_stock, reason, created_by, created_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		m.orgID, m.productID, m.kind, m.quantity, m.previous, m.current, m.reason, m.userID, m.at)
}

// CreateMovement — reglas:
// entrada suma, salida resta, ajuste suma la cantidad (puede ser negativa).
// El stock nunca queda negativo. El producto se bloquea mientras se mueve.
func CreateMovement(actor *SessionUser, orgID string, r MovementRequest) (*Movement, error) {
	if !IsID(r.ProductID) {
		return nil, Invalid("El producto es obligatorio.")
	}
	t := canonicalMovementType(r.Type)
	if t == "" {
		return nil, Invalid("El tipo de movimiento es obligatorio y debe ser válido.")
	}
	if (t == MovementEntry || t == MovementExit) && r.Quantity <= 0 {
		return nil, Invalid("La cantidad debe ser mayor a cero en entradas y salidas.")
	}
	if t == MovementAdjustment && r.Quantity == 0 {
		return nil, Invalid("La cantidad de un ajuste no puede ser cero.")
	}
	if r.Quantity > maxStock || r.Quantity < -maxStock {
		return nil, Invalid("La cantidad no puede pasar de 1,000,000 piezas.")
	}
	if runeLen(strVal(r.Reason)) > 500 {
		return nil, Invalid("El motivo no puede pasar de 500 caracteres.")
	}
	var id string
	err := withTx(func(tx *sql.Tx) error {
		var stock int
		var serialized bool
		var name string
		// Un producto eliminado ya no recibe movimientos (KAN-94).
		err := tx.QueryRow(`SELECT in_stock, is_serialized, name FROM products WHERE organization_id = ? AND id = ? AND deleted_at IS NULL FOR UPDATE`, orgID, r.ProductID).Scan(&stock, &serialized, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// El stock de un producto serializado siempre es igual a su número de
		// IMEI disponibles (KAN-144): entradas y salidas llevan sus IMEI (KAN-137).
		if serialized {
			if t == MovementAdjustment {
				return Invalid("Los ajustes no aplican a productos serializados; registra una entrada o salida con sus IMEI.")
			}
			if err := applySerialMovement(tx, orgID, r, t, name); err != nil {
				return err
			}
		} else if len(r.Serials) > 0 {
			return Invalid("El producto no es serializado; no lleva IMEI.")
		}
		delta := r.Quantity
		if t == MovementExit {
			delta = -r.Quantity
		}
		next := int64(stock) + int64(delta)
		if next > math.MaxInt32 {
			return Conflict("El stock resultante no es válido.")
		}
		if next < 0 {
			return Conflict("No hay stock suficiente para este movimiento.")
		}
		if _, err := tx.Exec(`UPDATE products SET in_stock = ? WHERE id = ?`, next, r.ProductID); err != nil {
			return err
		}
		id, err = insertMovement(tx, stockMovement{
			orgID: orgID, productID: r.ProductID, userID: actor.ID, kind: t,
			quantity: r.Quantity, previous: stock, current: int(next), reason: trimOrNil(r.Reason), at: time.Now().UTC(),
		})
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditMovements, id: id, target: name,
			detail: map[string]any{"type": t, "quantity": r.Quantity, "stock": auditChange{From: stock, To: next}}})
	})
	if err != nil {
		return nil, err
	}
	return GetMovement(orgID, id)
}

// applySerialMovement da de alta (entrada) o baja (salida) los IMEI de un
// movimiento. La baja marca la serie como 'Baja' y le pone deleted_at, igual
// que al borrar un producto, para liberar el IMEI. Exige un IMEI por pieza.
func applySerialMovement(tx *sql.Tx, orgID string, r MovementRequest, t, name string) error {
	serials, err := serialsForQuantity(r.Serials, r.Quantity, name)
	if err != nil {
		return err
	}
	if t == MovementEntry {
		return insertSerials(tx, orgID, r.ProductID, serials)
	}
	for _, imei := range serials {
		var serialID, productID, status string
		err := tx.QueryRow(`SELECT id, product_id, status FROM product_serials
			WHERE organization_id = ? AND imei = ? AND deleted_at IS NULL FOR UPDATE`, orgID, imei).Scan(&serialID, &productID, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return Invalid("El IMEI / serie %s no está registrado.", imei)
		}
		if err != nil {
			return err
		}
		if productID != r.ProductID {
			return Invalid("El IMEI / serie %s pertenece a otro producto.", imei)
		}
		if status != "Disponible" {
			return Invalid("El IMEI / serie %s no está disponible (estado %s).", imei, status)
		}
		if _, err := tx.Exec(`UPDATE product_serials SET status = 'Baja', deleted_at = UTC_TIMESTAMP() WHERE id = ?`, serialID); err != nil {
			return err
		}
	}
	return nil
}
