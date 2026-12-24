package models

import (
	"database/sql"
	"errors"
	"strings"

	"hook-repair/db"
)

// Role — fila de roles.
type Role struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	Active      bool     `json:"active"`
	// Protected — rol de la cuenta raíz: no se edita, desactiva ni elimina (KAN-157).
	Protected bool `json:"protected"`
}

// SaveRoleRequest — cuerpo para crear/editar un rol.
type SaveRoleRequest struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

// normalize limpia el nombre, quita permisos repetidos y valida que existan.
func (r *SaveRoleRequest) normalize() error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || runeLen(r.Name) > 100 {
		return Invalid("El nombre del rol es obligatorio (máximo 100 caracteres).")
	}
	seen := map[string]bool{}
	clean := []string{}
	invalid := []string{}
	for _, p := range r.Permissions {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		c := CanonicalPermission(p)
		if c == "" {
			invalid = append(invalid, p)
			continue
		}
		if !seen[strings.ToLower(c)] {
			seen[strings.ToLower(c)] = true
			clean = append(clean, c)
		}
	}
	if len(invalid) > 0 {
		return Invalid("Los siguientes permisos no son válidos: %s", strings.Join(invalid, ", "))
	}
	if len(clean) == 0 {
		return Invalid("Selecciona al menos un permiso para el rol.")
	}
	r.Permissions = clean
	return nil
}

const roleColumns = `id, name, permissions, active, is_protected`
const roleFrom = `roles`
const roleSelect = "SELECT " + roleColumns + " FROM " + roleFrom

func scanRole(sc interface{ Scan(...any) error }) (*Role, error) {
	var r Role
	var perms sql.NullString
	if err := sc.Scan(&r.ID, &r.Name, &perms, &r.Active, &r.Protected); err != nil {
		return nil, err
	}
	r.Permissions = jsonList(perms)
	return &r, nil
}

func GetRoles(orgID string, opts ListOptions) (Page[Role], error) {

	return readPage(opts, listSource{
		columns: roleColumns, from: roleFrom,
		where:       "organization_id = ? AND deleted_at IS NULL",
		search:      likeColumns("name", "CAST(permissions AS CHAR)"),
		sorts:       map[string]string{"id": "id", "name": "name"},
		defaultSort: "name", id: "id", active: "active",
	}, scanRole, orgID)
}

// GetRole por id dentro de la organización.
func GetRole(orgID, roleID string) (*Role, error) {
	return getRole(db.DB, orgID, roleID)
}

func getRole(q queryer, orgID, roleID string) (*Role, error) {
	r, err := scanRole(q.QueryRow(roleSelect+` WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, roleID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// ensureRoleNameFree da 409 si otro rol vivo de la organización ya tiene ese nombre.
func ensureRoleNameFree(q queryer, orgID, name, exceptID string) error {
	var exists bool
	err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM roles
		WHERE organization_id = ? AND UPPER(name) = UPPER(?) AND deleted_at IS NULL AND (? = '' OR id <> ?))`,
		orgID, name, exceptID, exceptID).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return Conflict("Un rol con el mismo nombre ya existe en la organización.")
	}
	return nil
}

// CreateRole crea un rol nuevo.
func CreateRole(actor *SessionUser, orgID string, r SaveRoleRequest) (*Role, error) {
	if err := r.normalize(); err != nil {
		return nil, err
	}
	var id string
	err := withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		if err := ensureNoPlatformPermissions(tx, orgID, r.Permissions); err != nil {
			return err
		}
		if err := ensureCanGrant(actor, r.Permissions); err != nil {
			return err
		}
		if err := ensureRoleNameFree(tx, orgID, r.Name, ""); err != nil {
			return err
		}
		var err error
		id, err = insert(tx, `INSERT INTO roles (organization_id, name, permissions, active) VALUES (?,?,?,1)`,
			orgID, r.Name, toJSON(r.Permissions))
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditRoles, id: id, target: r.Name,
			detail: map[string]any{"permissions": r.Permissions}})
	})
	if err != nil {
		return nil, err
	}
	return GetRole(orgID, id)
}

// UpdateRole cambia nombre y permisos. Si permissions se omite, solo cambia el
// nombre y conserva los permisos que el rol tenga al escribir la actualización.
func UpdateRole(actor *SessionUser, orgID, roleID string, r SaveRoleRequest) (*Role, error) {
	err := withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		before, err := getRole(tx, orgID, roleID)
		if err != nil {
			return err
		}
		if err := updateRoleLocked(tx, actor, orgID, before, r); err != nil {
			return err
		}
		after, err := getRole(tx, orgID, roleID)
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditUpdate, entity: auditRoles, id: roleID, target: after.Name,
			detail: auditDiff(before.auditFields(), after.auditFields())})
	})
	if err != nil {
		return nil, err
	}
	return GetRole(orgID, roleID)
}

// updateRoleLocked comprueba y guarda el rol, ya con lockOrganization tomado.
func updateRoleLocked(tx *sql.Tx, actor *SessionUser, orgID string, current *Role, r SaveRoleRequest) error {
	roleID := current.ID
	if err := ensureCanModifyRole(tx, actor, orgID, current); err != nil {
		return err
	}
	renameOnly := r.Permissions == nil
	if renameOnly {
		r.Permissions = current.Permissions
	}
	if err := r.normalize(); err != nil {
		return err
	}
	if renameOnly {
		if err := ensureRoleNameFree(tx, orgID, r.Name, roleID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE roles SET name=? WHERE organization_id=? AND id=?`, r.Name, orgID, roleID)
		return err
	}
	if err := ensureNoPlatformPermissions(tx, orgID, r.Permissions); err != nil {
		return err
	}
	if err := ensureCanGrant(actor, r.Permissions); err != nil {
		return err
	}
	if err := ensureRoleNameFree(tx, orgID, r.Name, roleID); err != nil {
		return err
	}
	if !IsAdminRole(r.Permissions) {
		if err := ensureAdminRemains(tx, orgID, "", roleID); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`UPDATE roles SET name=?, permissions=? WHERE organization_id=? AND id=?`,
		r.Name, toJSON(r.Permissions), orgID, roleID)
	return err
}

// SetRoleStatus activa o desactiva un rol.
func SetRoleStatus(actor *SessionUser, orgID, roleID string, active bool) error {
	return withTx(func(tx *sql.Tx) error {
		role, err := lockModifiableRole(tx, actor, orgID, roleID)
		if err != nil {
			return err
		}
		// Desactivar un rol con usuarios asignados impediría reactivarlos después:
		// primero hay que reasignarlos (KAN-154).
		if !active {
			n, err := countRoleUsers(tx, orgID, roleID)
			if err != nil {
				return err
			}
			if n > 0 {
				return Conflict("No puedes desactivar un rol con usuarios asignados; reasígnalos primero.")
			}
		}
		if _, err := tx.Exec(`UPDATE roles SET active=? WHERE organization_id=? AND id=?`, active, orgID, roleID); err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: statusAction(active), entity: auditRoles, id: roleID, target: role.Name})
	})
}

// lockModifiableRole toma el candado de la organización y comprueba que el actor
// pueda modificar el rol tal como está en ese momento, que devuelve.
func lockModifiableRole(tx *sql.Tx, actor *SessionUser, orgID, roleID string) (*Role, error) {
	if err := lockOrganization(tx, orgID); err != nil {
		return nil, err
	}
	role, err := getRole(tx, orgID, roleID)
	if err != nil {
		return nil, err
	}
	return role, ensureCanModifyRole(tx, actor, orgID, role)
}

func (r *Role) auditFields() map[string]any {
	return map[string]any{"name": r.Name, "permissions": r.Permissions}
}

// FindRoleByName busca un rol de la organización por nombre (sin distinguir mayúsculas).
func FindRoleByName(orgID, name string) (*Role, error) {
	r, err := scanRole(db.DB.QueryRow(roleSelect+` WHERE organization_id = ? AND LOWER(name) = LOWER(?) AND deleted_at IS NULL LIMIT 1`, orgID, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}
