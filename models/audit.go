package models

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"slices"
	"time"

	"hook-repair/db"
)

// ── Bitácora ───────────────────────────────────────────────────────────
//
// Cada cambio importante deja una fila en audit_log dentro de su misma
// transacción: si no se puede registrar, el cambio tampoco se guarda. La app
// solo inserta y lee; no hay forma de editar ni borrar la bitácora desde ella.
// Nunca se guardan contraseñas, códigos ni cookies en el detalle.

// Acciones de la bitácora.
const (
	AuditLogin         = "login"
	AuditLoginFailed   = "login_failed"
	AuditLogout        = "logout"
	AuditWrongPassword = "wrong_password" // al cambiar los datos propios
	AuditCreate        = "create"
	AuditUpdate        = "update"
	AuditActivate      = "activate"
	AuditDeactivate    = "deactivate"
	AuditDelete        = "delete"

	AuditTwoFactorOn     = "2fa_on"
	AuditTwoFactorOff    = "2fa_off"
	AuditTwoFactorReset  = "2fa_reset"
	AuditTwoFactorCodes  = "2fa_codes"  // códigos de respaldo nuevos
	AuditTwoFactorFailed = "2fa_failed" // contraseña correcta, código no
)

// Tipos de registro propios de la bitácora. Los catálogos usan los nombres de
// deletableTables ("products", "clients"…).
const (
	auditUsers          = "users"
	auditRoles          = "roles"
	auditOrganizations  = "organizations"
	auditProducts       = "products"
	auditMovements      = "movements"
	auditPurchaseOrders = "purchase-orders"
	auditReceipts       = "goods-receipts"
)

var auditEntities = []string{
	auditUsers, auditRoles, auditOrganizations, auditProducts, auditMovements, auditPurchaseOrders, auditReceipts,
	"categories", "brands", "models", "services", "clients", "suppliers",
}

// auditTargetLen — largo de audit_log.target.
const auditTargetLen = 255

// auditEvent — lo que pasó. orgID es la organización afectada ("" si no hay).
type auditEvent struct {
	orgID, action, entity, id string
	target                    string // nombre del registro en ese momento
	detail                    map[string]any
}

// auditChange — valor anterior y nuevo de un campo del detalle.
type auditChange struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// auditDiff deja solo los campos que cambiaron entre dos fotos del registro.
func auditDiff(before, after map[string]any) map[string]any {
	changes := map[string]any{}
	for field, value := range after {
		if !reflect.DeepEqual(before[field], value) {
			changes[field] = auditChange{From: before[field], To: value}
		}
	}
	return changes
}

func statusAction(active bool) string {
	if active {
		return AuditActivate
	}
	return AuditDeactivate
}

// recordAudit guarda el evento con el usuario y la IP de quien actúa.
func recordAudit(ex execer, actor *SessionUser, e auditEvent) error {
	var detail any
	if len(e.detail) > 0 {
		b, err := json.Marshal(e.detail)
		if err != nil {
			return err
		}
		detail = string(b)
	}
	target := []rune(e.target)
	if len(target) > auditTargetLen {
		target = target[:auditTargetLen]
	}
	_, err := ex.Exec(`INSERT INTO audit_log
		(organization_id, user_id, action, entity, entity_id, target, ip, detail, created_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		idOrNil(&e.orgID), idOrNil(&actor.ID), e.action, e.entity, idOrNil(&e.id), string(target), actor.IP, detail, time.Now().UTC())
	return err
}

// recordOwnAudit registra algo que el usuario hizo sobre su propia cuenta.
func recordOwnAudit(ex execer, actor *SessionUser, action string, detail map[string]any) error {
	return recordAudit(ex, actor, auditEvent{
		orgID: actor.OrganizationID, action: action, entity: auditUsers, id: actor.ID, target: actor.Name, detail: detail,
	})
}

// auditCatalog registra un cambio de estado o una baja de un catálogo.
func auditCatalog(tx *sql.Tx, actor *SessionUser, action, kind, orgID, id string) error {
	var name string
	if err := tx.QueryRow(`SELECT name FROM `+deletableTables[kind]+` WHERE organization_id = ? AND id = ?`, orgID, id).Scan(&name); err != nil {
		return err
	}
	return recordAudit(tx, actor, auditEvent{orgID: orgID, action: action, entity: kind, id: id, target: name})
}

// RecordLogin deja constancia de una entrada correcta y de si usó un código de respaldo.
func RecordLogin(u *SessionUser, backupCode bool) error {
	var detail map[string]any
	if backupCode {
		detail = map[string]any{"backupCode": true}
	}
	return recordOwnAudit(db.DB, u, AuditLogin, detail)
}

// RecordLoginFailure deja constancia de un intento fallido. Si el correo no es de
// ninguna cuenta no se guarda lo que se escribió (a veces es una contraseña): la
// fila queda sin organización y solo la ve la plataforma.
func RecordLoginFailure(email, ip string) error {
	e := auditEvent{action: AuditLoginFailed, entity: auditUsers}
	err := db.DB.QueryRow(`SELECT organization_id, id, name FROM users WHERE email_live = ?`, email).Scan(&e.orgID, &e.id, &e.target)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	return recordAudit(db.DB, &SessionUser{IP: ip}, e)
}

// ── Lectura ────────────────────────────────────────────────────────────

// AuditEntry — fila de la bitácora.
type AuditEntry struct {
	ID           string          `json:"id"`
	CreatedAtUtc time.Time       `json:"createdAtUtc"`
	UserName     string          `json:"userName"` // vacío si nadie había iniciado sesión
	Action       string          `json:"action"`
	Entity       string          `json:"entity"`
	EntityID     string          `json:"entityId"`
	Target       string          `json:"target"`
	IP           string          `json:"ip"`
	Detail       json.RawMessage `json:"detail"`
}

func scanAuditEntry(sc rowScanner) (*AuditEntry, error) {
	var e AuditEntry
	var detail sql.NullString
	if err := sc.Scan(&e.ID, &e.CreatedAtUtc, &e.UserName, &e.Action, &e.Entity, &e.EntityID, &e.Target, &e.IP, &detail); err != nil {
		return nil, err
	}
	e.CreatedAtUtc = e.CreatedAtUtc.UTC()
	e.Detail = json.RawMessage("null")
	if detail.Valid {
		e.Detail = json.RawMessage(detail.String)
	}
	return &e, nil
}

// GetAudit pagina la bitácora de la organización del usuario. La plataforma ve
// además lo que su personal hizo en otras organizaciones y los intentos de
// entrar con correos que no existen. Un taller ve lo que la plataforma cambió en
// él, sin la IP de quien lo hizo.
func GetAudit(viewer *SessionUser, entity string, opts ListOptions) (Page[AuditEntry], error) {
	where, args := "a.organization_id = ?", []any{viewer.OrganizationID}
	ip := "IF(u.organization_id <> a.organization_id, '', a.ip)"
	if viewer.IsPlatform {
		where = "(a.organization_id = ? OR a.organization_id IS NULL OR u.organization_id = ?)"
		args = append(args, viewer.OrganizationID)
		ip = "a.ip"
	}
	if entity != "" {
		if !slices.Contains(auditEntities, entity) {
			return Page[AuditEntry]{Items: []AuditEntry{}}, Invalid("entity no es válido.")
		}
		where += " AND a.entity = ?"
		args = append(args, entity)
	}
	return readPage(opts, listSource{
		columns: "a.id, a.created_at, COALESCE(u.name, ''), a.action, a.entity, COALESCE(a.entity_id, ''), a.target, " + ip + ", a.detail",
		from:    "audit_log a LEFT JOIN users u ON u.id = a.user_id",
		where:   where,
		search:  likeColumns("u.name", "a.target", ip),
		// El id crece con la fecha y ya viene ordenado en idx_audit_log_org.
		sorts:       map[string]string{"date": "a.id"},
		defaultSort: "-date", id: "a.id",
	}, scanAuditEntry, args...)
}
