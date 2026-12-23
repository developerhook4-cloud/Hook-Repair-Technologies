package models

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// ── Eliminar ───────────────────────────────────────────────────────────
//
// "Eliminar" no borra la fila: llena deleted_at y la desactiva. Así lo que ya
// la usa (órdenes, movimientos, productos…) conserva su historial, pero deja de
// aparecer en las listas y su nombre se puede volver a usar.

// deletableTables — catálogos que se eliminan con DeleteCatalogRecord.
var deletableTables = map[string]string{
	"categories": "categories",
	"brands":     "brands",
	"models":     "device_models",
	"services":   "repair_services",
	"clients":    "customers",
	"suppliers":  "suppliers",
	"products":   "products",
}

// DeleteCatalogRecord elimina un registro de uno de los catálogos de arriba.
func DeleteCatalogRecord(kind, orgID, id string) error {
	return deleteCatalogRecord(kind, orgID, id, nil)
}

// DeleteBrand permite comprobar en la misma transacción el conteo que vio el usuario.
func DeleteBrand(orgID, id string, expectedModelCount *int64) error {
	return deleteCatalogRecord("brands", orgID, id, expectedModelCount)
}

func deleteCatalogRecord(kind, orgID, id string, expectedModelCount *int64) error {
	table, ok := deletableTables[kind]
	if !ok {
		return errors.New("catálogo desconocido: " + kind)
	}
	return withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE `+table+` SET deleted_at = UTC_TIMESTAMP(), active = 0
			WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		// El UPDATE mantiene bloqueada la fila mientras se revisan sus órdenes.
		// Si hay una orden abierta se revierte la baja junto con la transacción.
		if err := rejectOpenPurchaseOrder(tx, kind, orgID, id); err != nil {
			return err
		}
		// Los modelos de una marca eliminada se van con ella.
		if kind == "brands" {
			res, err := tx.Exec(`UPDATE device_models SET deleted_at = UTC_TIMESTAMP(), active = 0
				WHERE organization_id = ? AND brand_id = ? AND deleted_at IS NULL`, orgID, id)
			if err != nil || expectedModelCount == nil {
				return err
			}
			count, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if count != *expectedModelCount {
				return Conflict("La cantidad de modelos asociados cambió. Vuelve a abrir la confirmación para revisar el conteo actual.")
			}
			return nil
		}
		// Las series (IMEI) de un producto eliminado se liberan para poder
		// registrarlas de nuevo (KAN-144).
		if kind == "products" {
			_, err = tx.Exec(`UPDATE product_serials SET deleted_at = UTC_TIMESTAMP()
				WHERE organization_id = ? AND product_id = ? AND deleted_at IS NULL`, orgID, id)
		}
		// Los teléfonos de un cliente o proveedor eliminado se van con él (KAN-101).
		if err == nil && (kind == "clients" || kind == "suppliers") {
			owner := ownerCustomer
			if kind == "suppliers" {
				owner = ownerSupplier
			}
			err = deletePhones(tx, owner, id)
		}
		return err
	})
}

func rejectOpenPurchaseOrder(tx *sql.Tx, kind, orgID, id string) error {
	var reference, entity string
	switch kind {
	case "products":
		reference = `purchase_order_lines l JOIN purchase_orders po ON po.id = l.purchase_order_id WHERE l.product_id = ?`
		entity = "el producto"
	case "suppliers":
		reference = `purchase_orders po WHERE po.supplier_id = ?`
		entity = "el proveedor"
	default:
		return nil
	}

	var orderNumber int
	err := tx.QueryRow(`SELECT po.id FROM `+reference+`
		AND po.organization_id = ? AND po.status NOT IN (?, ?) LIMIT 1`, id, orgID, POReceived, POCanceled).
		Scan(&orderNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return Conflict("No se puede eliminar %s porque está asociado a la orden de compra abierta #%d.", entity, orderNumber)
}

// DeleteUser elimina un usuario (no puede ser el último administrador).
func DeleteUser(actor *SessionUser, orgID, userID string) error {
	u, err := GetUser(orgID, userID)
	if err != nil {
		return err
	}
	if err := ensureCanTouchUser(actor, orgID, u); err != nil {
		return err
	}
	// Comprobar y eliminar van en una sola transacción con el candado de la
	// organización: dos eliminaciones simultáneas no pueden dejarla sin
	// administrador (KAN-154).
	return withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		if err := ensureAdminRemains(tx, orgID, userID, ""); err != nil {
			return err
		}
		// Eliminar también invalida sus sesiones (KAN-143).
		_, err := tx.Exec(`UPDATE users SET deleted_at = UTC_TIMESTAMP(), active = 0, session_version = session_version + 1
			WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, userID)
		return err
	})
}

// DeleteRole elimina un rol que ya no tenga usuarios.
func DeleteRole(actor *SessionUser, orgID, roleID string) error {
	role, err := GetRole(orgID, roleID)
	if err != nil {
		return err
	}
	if err := ensureCanModifyRole(actor, orgID, role); err != nil {
		return err
	}
	// La cuenta de usuarios y la baja del rol van bajo el candado de la
	// organización: asignar un usuario al rol toma el mismo candado, así no queda
	// nadie con un rol eliminado (KAN-154).
	return withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		users, err := countRoleUsers(tx, orgID, roleID)
		if err != nil {
			return err
		}
		if users > 0 {
			return Conflict("No se puede eliminar el rol porque tiene %d usuario(s) asignado(s). Cámbialos de rol primero.", users)
		}
		_, err = tx.Exec(`UPDATE roles SET deleted_at = UTC_TIMESTAMP(), active = 0
			WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, roleID)
		return err
	})
}

// countRoleUsers cuenta los usuarios no eliminados asignados a un rol.
func countRoleUsers(q queryer, orgID, roleID string) (int, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM users WHERE organization_id = ? AND role_id = ? AND deleted_at IS NULL`,
		orgID, roleID).Scan(&n)
	return n, err
}

// rolePermissionsLocked lee el rol, ya con el candado de la organización tomado.
func rolePermissionsLocked(tx *sql.Tx, orgID, roleID string) ([]string, bool, error) {
	var perms sql.NullString
	var active bool
	err := tx.QueryRow(`SELECT permissions, active FROM roles WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`,
		orgID, roleID).Scan(&perms, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, Invalid("El rol no pertenece a esta organización.")
	}
	return jsonList(perms), active, err
}

// roleForAssignmentLocked exige que el rol siga vivo y activo antes de asignarlo.
func roleForAssignmentLocked(tx *sql.Tx, orgID, roleID string) ([]string, error) {
	perms, active, err := rolePermissionsLocked(tx, orgID, roleID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, Invalid("No se puede asignar un rol inactivo.")
	}
	return perms, nil
}

// queryer — lo que comparten *sql.DB y *sql.Tx para leer.
type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// lockOrganization toma el candado de la organización (SELECT ... FOR UPDATE
// sobre su fila) hasta el fin de la transacción. Toda operación que compruebe y
// luego cambie administradores, roles o la asignación de rol de un usuario lo
// toma primero: así dos peticiones simultáneas se serializan por organización y
// la segunda ve lo que dejó la primera (KAN-154). Debe ser lo primero que lee la
// transacción, para que sus lecturas posteriores vean lo ya confirmado.
func lockOrganization(tx *sql.Tx, orgID string) error {
	var id string
	err := tx.QueryRow(`SELECT id FROM organizations WHERE id = ? FOR UPDATE`, orgID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ── Siempre debe quedar un administrador ───────────────────────────────

// IsAdminRole — un rol "administrador" es el que puede administrar usuarios y roles.
func IsAdminRole(perms []string) bool {
	return HasPermission(perms, UpdateUsers) && HasPermission(perms, UpdateRoles)
}

// adminCandidateFilter — prefiltro en SQL de los roles que podrían ser de
// administrador: llevan "*" o Users.Update y Roles.Update (sin distinguir
// mayúsculas, como HasPermission). Es un filtro grueso: IsAdminRole confirma.
// Así no se traen a Go los usuarios de toda la organización (KAN-153).
const adminCandidateFilter = `(LOWER(CAST(r.permissions AS CHAR)) LIKE '%"*"%'
	OR (LOWER(CAST(r.permissions AS CHAR)) LIKE '%"users.update"%'
	    AND LOWER(CAST(r.permissions AS CHAR)) LIKE '%"roles.update"%'))`

// otherAdminExists dice si hay al menos un usuario activo con rol de
// administrador, sin contar al usuario exceptUserID ni a los que tienen el rol
// exceptRoleID. Corta en el primero que encuentra. Para que la respuesta valga,
// quien la usa para decidir un cambio debe tener tomado lockOrganization.
func otherAdminExists(q queryer, orgID, exceptUserID, exceptRoleID string) (bool, error) {
	rows, err := q.Query(`
		SELECT r.permissions
		FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.organization_id = ? AND u.active = 1 AND u.deleted_at IS NULL
		  AND r.active = 1 AND r.deleted_at IS NULL
		  AND (? = '' OR u.id <> ?) AND (? = '' OR u.role_id <> ?)
		  AND `+adminCandidateFilter,
		orgID, exceptUserID, exceptUserID, exceptRoleID, exceptRoleID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var perms sql.NullString
		if err := rows.Scan(&perms); err != nil {
			return false, err
		}
		if IsAdminRole(jsonList(perms)) {
			return true, nil
		}
	}
	return false, rows.Err()
}

var errLastAdmin = Conflict("Debe quedar al menos un administrador activo en la organización. Crea o asigna otro administrador antes de hacer este cambio.")

// ensureAdminRemains revisa que, si el usuario (o el rol) deja de ser
// administrador, quede al menos otro.
// Debe llamarse con el candado de la organización tomado (lockOrganization).
func ensureAdminRemains(q queryer, orgID, userID, roleID string) error {
	other, err := otherAdminExists(q, orgID, userID, roleID)
	if err != nil {
		return err
	}
	if other {
		return nil
	}
	// No queda otro: solo es problema si el afectado sí era administrador.
	affected, err := otherAdminExists(q, orgID, "", "")
	if err != nil {
		return err
	}
	if affected {
		return errLastAdmin
	}
	return nil
}

// ── Validaciones compartidas ───────────────────────────────────────────

// ValidatePassword — mínimo 8 caracteres, con al menos una letra y un número.
func ValidatePassword(p string) error {
	if runeLen(p) < 8 {
		return Invalid("La contraseña debe tener al menos 8 caracteres.")
	}
	if len(p) > 72 {
		return Invalid("La contraseña no puede pasar de 72 caracteres.")
	}
	var letter, digit bool
	for _, r := range p {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return Invalid("La contraseña debe tener al menos una letra y un número.")
	}
	return nil
}

var phoneChars = regexp.MustCompile(`^[0-9+\-\s().]+$`)

// phoneLength — dígitos de un teléfono mexicano sin lada de país.
const phoneLength = 10

// phoneDigits valida el teléfono y devuelve sus 10 dígitos. Se permiten +,
// espacios, guiones, puntos y paréntesis al escribirlo; el prefijo +52 o 52
// (12 dígitos en total) se quita. Cualquier otro largo es error.
func phoneDigits(label, phone string, required bool) (string, error) {
	return phoneDigitsKeeping(label, phone, required, nil)
}

// phoneDigitsKeeping es phoneDigits, pero un número cuyos dígitos ya están
// guardados en el registro que se edita (`stored`) se acepta aunque no tenga 10:
// son teléfonos de antes de la regla y no deben bloquear otras ediciones.
func phoneDigitsKeeping(label, phone string, required bool, stored map[string]bool) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		if required {
			return "", Invalid("El %s es obligatorio.", label)
		}
		return "", nil
	}
	if !phoneChars.MatchString(phone) || strings.Contains(phone[1:], "+") {
		return "", Invalid("El %s solo puede tener números (el + solo va al inicio).", label)
	}
	digits := onlyDigits(phone)
	if stored[digits] {
		return digits, nil
	}
	if len(digits) == phoneLength+2 && strings.HasPrefix(digits, "52") {
		digits = digits[2:]
	}
	if len(digits) != phoneLength {
		return "", Invalid("El %s debe tener exactamente 10 dígitos.", label)
	}
	return digits, nil
}

// validPhone — solo números (se permiten +, espacios, guiones y paréntesis) y
// exactamente 10 dígitos; acepta el prefijo +52 / 52.
func validPhone(label, phone string, required bool) error {
	_, err := phoneDigits(label, phone, required)
	return err
}

// rfcPattern — RFC de persona moral (12) o física (13), formato del SAT.
var rfcPattern = regexp.MustCompile(`^[A-ZÑ&]{3,4}[0-9]{6}[A-Z0-9]{3}$`)

// ValidRFC dice si el RFC tiene el formato del SAT.
func ValidRFC(rfc string) bool {
	return rfcPattern.MatchString(strings.ToUpper(strings.TrimSpace(rfc)))
}
