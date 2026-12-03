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
	r, err := scanRole(db.DB.QueryRow(roleSelect+` WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, roleID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

func roleNameTaken(orgID, name, exceptID string) (bool, error) {
	var exists bool
	err := db.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM roles
		WHERE organization_id = ? AND UPPER(name) = UPPER(?) AND deleted_at IS NULL AND (? = '' OR id <> ?))`,
		orgID, name, exceptID, exceptID).Scan(&exists)
	return exists, err
}

// CreateRole crea un rol nuevo.
func CreateRole(actor *SessionUser, orgID string, r SaveRoleRequest) (*Role, error) {
	if err := r.normalize(); err != nil {
		return nil, err
	}
	if err := ensureNoPlatformPermissions(orgID, r.Permissions); err != nil {
		return nil, err
	}
	if err := ensureCanGrant(actor, r.Permissions); err != nil {
		return nil, err
	}
	taken, err := roleNameTaken(orgID, r.Name, "")
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, Conflict("Un rol con el mismo nombre ya existe en la organización.")
	}
	id, err := insert(db.DB, `INSERT INTO roles (organization_id, name, permissions, active) VALUES (?,?,?,1)`,
		orgID, r.Name, toJSON(r.Permissions))
	if err != nil {
		return nil, err
	}
	return GetRole(orgID, id)
}

// UpdateRole cambia nombre y permisos. Si permissions se omite, solo cambia el
// nombre y conserva los permisos que el rol tenga al escribir la actualización.
func UpdateRole(actor *SessionUser, orgID, roleID string, r SaveRoleRequest) (*Role, error) {
	current, err := GetRole(orgID, roleID)
	if err != nil {
		return nil, err
	}
	if err := ensureCanModifyRole(actor, orgID, current); err != nil {
		return nil, err
	}
	renameOnly := r.Permissions == nil
	if renameOnly {
		r.Permissions = current.Permissions
	}
	if err := r.normalize(); err != nil {
		return nil, err
	}
	if !renameOnly {
		if err := ensureNoPlatformPermissions(orgID, r.Permissions); err != nil {
			return nil, err
		}
		if err := ensureCanGrant(actor, r.Permissions); err != nil {
			return nil, err
		}
	}
	taken, err := roleNameTaken(orgID, r.Name, roleID)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, Conflict("Un rol con el mismo nombre ya existe en la organización.")
	}
	// Los cambios de permisos y el renombrado se serializan con las operaciones
	// sobre usuarios del rol. Un renombrado relee los permisos bajo ese candado.
	err = withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		if renameOnly {
			perms, _, err := rolePermissionsLocked(tx, orgID, roleID)
			if err != nil {
				return err
			}
			r.Permissions = perms
		} else if !IsAdminRole(r.Permissions) {
			if err := ensureAdminRemains(tx, orgID, "", roleID); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE roles SET name=?, permissions=? WHERE organization_id=? AND id=?`,
			r.Name, toJSON(r.Permissions), orgID, roleID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return GetRole(orgID, roleID)
}

// SetRoleStatus activa o desactiva un rol.
func SetRoleStatus(actor *SessionUser, orgID, roleID string, active bool) error {
	role, err := GetRole(orgID, roleID)
	if err != nil {
		return err
	}
	if err := ensureCanModifyRole(actor, orgID, role); err != nil {
		return err
	}
	// Desactivar un rol con usuarios asignados impediría reactivarlos después:
	// primero hay que reasignarlos. La cuenta y el cambio van bajo el candado de
	// la organización para serializarlos con altas y cambios de rol (KAN-154).
	return withTx(func(tx *sql.Tx) error {
		if !active {
			if err := lockOrganization(tx, orgID); err != nil {
				return err
			}
			n, err := countRoleUsers(tx, orgID, roleID)
			if err != nil {
				return err
			}
			if n > 0 {
				return Conflict("No puedes desactivar un rol con usuarios asignados; reasígnalos primero.")
			}
		}
		_, err := tx.Exec(`UPDATE roles SET active=? WHERE organization_id=? AND id=?`, active, orgID, roleID)
		return err
	})
}

// FindRoleByName busca un rol de la organización por nombre (sin distinguir mayúsculas).
func FindRoleByName(orgID, name string) (*Role, error) {
	r, err := scanRole(db.DB.QueryRow(roleSelect+` WHERE organization_id = ? AND LOWER(name) = LOWER(?) AND deleted_at IS NULL LIMIT 1`, orgID, name))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}
