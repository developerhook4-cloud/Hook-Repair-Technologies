package models

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
	"maps"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"hook-repair/db"
	"hook-repair/env"
)

// bcryptCost — factor de trabajo de bcrypt.
const bcryptCost = 12

// HashPassword genera el hash bcrypt de una contraseña.
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	return string(b), err
}

// dummyHash — hash bcrypt ficticio (mismo costo que los reales), calculado una
// sola vez, para igualar tiempos de Authenticate cuando el usuario no existe.
var dummyHash = sync.OnceValues(func() (string, error) {
	return HashPassword("hook-repair-dummy-password")
})

// CheckPassword compara la contraseña con el hash.
func CheckPassword(plain, hash string) bool {
	if strings.TrimSpace(hash) == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// User — fila de users con su rol. PasswordHash nunca sale en el JSON.
type User struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	RoleID   string `json:"roleId"`
	RoleName string `json:"roleName"`
	Role     string `json:"role"` // alias de roleName (tablas del frontend)
	Active   bool   `json:"active"`
	IsActive bool   `json:"isActive"` // alias de active (vista de organizaciones)
	// TwoFactor — tiene activa la verificación en dos pasos.
	TwoFactor bool `json:"twoFactor"`
}

const userColumns = `u.id, u.name, u.email, u.role_id, COALESCE(r.name, 'Sin Rol'), u.active, u.totp_secret IS NOT NULL`
const userFrom = `users u LEFT JOIN roles r ON r.id = u.role_id`
const userSelect = "SELECT " + userColumns + " FROM " + userFrom

func scanUser(sc interface{ Scan(...any) error }) (*User, error) {
	var u User
	if err := sc.Scan(&u.ID, &u.Name, &u.Email, &u.RoleID, &u.RoleName, &u.Active, &u.TwoFactor); err != nil {
		return nil, err
	}
	u.Role, u.IsActive = u.RoleName, u.Active
	return &u, nil
}

func GetUsers(orgID string, opts ListOptions) (Page[User], error) {

	return readPage(opts, listSource{
		columns: userColumns, from: userFrom,
		where:       "u.organization_id = ? AND u.deleted_at IS NULL",
		search:      likeColumns("u.name", "u.email"),
		sorts:       map[string]string{"id": "u.id", "name": "u.name", "email": "u.email", "role": "r.name", "active": "u.active"},
		defaultSort: "name", id: "u.id", active: "u.active",
	}, scanUser, orgID)
}

// GetUser — un usuario de la organización.
func GetUser(orgID, userID string) (*User, error) {
	return getUser(db.DB, orgID, userID)
}

func getUser(q queryer, orgID, userID string) (*User, error) {
	u, err := scanUser(q.QueryRow(userSelect+` WHERE u.organization_id = ? AND u.id = ? AND u.deleted_at IS NULL`, orgID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// MaxEmailLen — largo máximo de un correo (la columna es VARCHAR(255)).
const MaxEmailLen = 255

// SaveUserRequest — cuerpo para crear/editar un usuario (Configuración → Empleados
// y Organizaciones → usuarios).
type SaveUserRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	RoleID   string `json:"roleId"`
	Active   *bool  `json:"active"`
}

func (r *SaveUserRequest) normalize(requirePassword bool) error {
	r.Name = strings.TrimSpace(r.Name)
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))
	if r.Name == "" || runeLen(r.Name) > 150 {
		return Invalid("El nombre es obligatorio (máximo 150 caracteres).")
	}
	if !validPersonName(r.Name) {
		return Invalid("El nombre solo puede tener letras, espacios, puntos, apóstrofes o guiones.")
	}
	if r.Email == "" || !IsEmail(r.Email) || runeLen(r.Email) > MaxEmailLen {
		return Invalid("El email es obligatorio y debe ser válido.")
	}
	if requirePassword && strings.TrimSpace(r.Password) == "" {
		return Invalid("La contraseña es obligatoria.")
	}
	if r.Password != "" {
		return ValidatePassword(r.Password)
	}
	return nil
}

func emailTaken(q queryer, email, exceptID string) (bool, error) {
	var exists bool
	// email_live es el correo solo si no está eliminado: usa el índice único
	// uq_users_email en vez de email + deleted_at (KAN-153).
	err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE email_live = ? AND (? = '' OR id <> ?))`,
		email, exceptID, exceptID).Scan(&exists)
	return exists, err
}

// errEmailUnavailable — respuesta única cuando el correo no se puede usar (ya
// existe en cualquier organización o está reservado): no revela cuál de los casos
// es, para no poder enumerar correos de otras organizaciones (KAN-165).
var errEmailUnavailable = Conflict("No se pudo usar ese correo electrónico.")

// seedAdminEmail es el correo de la cuenta raíz: SEED_ADMIN_EMAIL o, si falta,
// admin@hookrepair.com.
func seedAdminEmail() string { return db.SeedAdminEmail() }

// ensureEmailAvailable revisa que el correo no esté en uso por otro usuario ni
// sea el reservado de la cuenta raíz fuera de la organización de plataforma.
func ensureEmailAvailable(q queryer, orgID, email, exceptUserID string) error {
	if email == seedAdminEmail() {
		platform, err := isPlatformOrganization(q, orgID)
		if err != nil {
			return err
		}
		if !platform {
			return errEmailUnavailable
		}
	}
	taken, err := emailTaken(q, email, exceptUserID)
	if err != nil {
		return err
	}
	if taken {
		return errEmailUnavailable
	}
	return nil
}

// CreateUser crea un usuario en la organización. El rol es obligatorio.
func CreateUser(actor *SessionUser, orgID string, r SaveUserRequest) (*User, error) {
	if err := r.normalize(true); err != nil {
		return nil, err
	}
	if r.RoleID == "" {
		return nil, Invalid("El rol es obligatorio.")
	}
	if !IsID(r.RoleID) {
		return nil, Invalid("El rol no es válido.")
	}
	hash, err := HashPassword(r.Password)
	if err != nil {
		return nil, err
	}
	active := true
	if r.Active != nil {
		active = *r.Active
	}
	// El rol se comprueba bajo el candado de la organización: DeleteRole y
	// UpdateRole toman el mismo, así no se asigna un rol que se está eliminando ni
	// uno que acaba de ganar permisos (KAN-154).
	var id string
	err = withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		if err := ensureCanAssignRole(tx, actor, orgID, r.RoleID); err != nil {
			return err
		}
		if _, err := roleForAssignmentLocked(tx, orgID, r.RoleID); err != nil {
			return err
		}
		if err := ensureEmailAvailable(tx, orgID, r.Email, ""); err != nil {
			return err
		}
		var err error
		id, err = insert(tx, `INSERT INTO users (organization_id, role_id, name, email, password_hash, active)
			VALUES (?,?,?,?,?,?)`, orgID, r.RoleID, r.Name, r.Email, hash, active)
		if err != nil {
			return err
		}
		created, err := getUser(tx, orgID, id)
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditCreate, entity: auditUsers, id: id, target: created.Name, detail: created.auditFields()})
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, errEmailUnavailable
		}
		return nil, err
	}
	return GetUser(orgID, id)
}

// ensureCanAssignRole — el rol existe en la organización y el actor tiene todos
// sus permisos.
func ensureCanAssignRole(q queryer, actor *SessionUser, orgID, roleID string) error {
	role, err := getRole(q, orgID, roleID)
	if errors.Is(err, ErrNotFound) {
		return Invalid("El rol no pertenece a esta organización.")
	}
	if err != nil {
		return err
	}
	return ensureCanTouchRole(q, actor, orgID, role)
}

var (
	errOwnCredentials = Invalid("Tu correo y tu contraseña se cambian desde Configuración → Perfil, con tu contraseña actual.")
	errStatusDenied   = Forbidden("No tienes permiso para activar o desactivar usuarios.")
)

// UpdateUser edita nombre, email, rol, estado y (si viene) contraseña de un
// usuario. Cambiar el estado exige además statusPermission, el mismo permiso que
// pide la ruta de estado. El correo y la contraseña propios no se cambian aquí:
// UpdateProfile exige la contraseña actual.
func UpdateUser(actor *SessionUser, orgID, userID, statusPermission string, r SaveUserRequest) (*User, error) {
	if err := r.normalize(false); err != nil {
		return nil, err
	}
	if r.RoleID != "" && !IsID(r.RoleID) {
		return nil, Invalid("El rol no es válido.")
	}
	// bcrypt es lento: se calcula antes de tomar el candado de la organización.
	hash := ""
	if r.Password != "" {
		var err error
		if hash, err = HashPassword(r.Password); err != nil {
			return nil, err
		}
	}
	err := withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		before, err := getUser(tx, orgID, userID)
		if err != nil {
			return err
		}
		if err := updateUserLocked(tx, actor, orgID, before, statusPermission, hash, r); err != nil {
			return err
		}
		after, err := getUser(tx, orgID, userID)
		if err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditUpdate, entity: auditUsers, id: userID, target: after.Name,
			detail: withPasswordChange(auditDiff(before.auditFields(), after.auditFields()), hash != "")})
	})
	if IsUniqueViolation(err) {
		return nil, errEmailUnavailable
	}
	if err != nil {
		return nil, err
	}
	return GetUser(orgID, userID)
}

// updateUserLocked comprueba y guarda los cambios, ya con lockOrganization
// tomado. hash es el de la contraseña nueva, o "" si no cambia.
func updateUserLocked(tx *sql.Tx, actor *SessionUser, orgID string, current *User, statusPermission, hash string, r SaveUserRequest) error {
	userID := current.ID
	if err := ensureCanTouchUser(tx, actor, orgID, current); err != nil {
		return err
	}
	changeStatus := r.Active != nil && *r.Active != current.Active
	if changeStatus && !actor.Can(statusPermission) {
		return errStatusDenied
	}
	if r.RoleID != "" && r.RoleID != current.RoleID {
		if err := ensureCanAssignRole(tx, actor, orgID, r.RoleID); err != nil {
			return err
		}
	}
	changeCredentials := hash != "" || r.Email != current.Email
	if changeCredentials && actor.ID == userID {
		return errOwnCredentials
	}
	if err := ensureEmailAvailable(tx, orgID, r.Email, userID); err != nil {
		return err
	}
	roleID := current.RoleID
	if r.RoleID != "" {
		roleID = r.RoleID
	}
	if r.RoleID != "" || changeStatus {
		perms, err := roleForAssignmentLocked(tx, orgID, roleID)
		if err != nil {
			return err
		}
		if !IsAdminRole(perms) {
			if err := ensureAdminRemains(tx, orgID, userID, ""); err != nil {
				return err
			}
		}
	}
	query := `UPDATE users SET name=?, email=?, role_id=?`
	args := []any{r.Name, r.Email, roleID}
	if hash != "" {
		query += `, password_hash=?`
		args = append(args, hash)
	}
	// Cambiar el correo o la contraseña invalida las sesiones abiertas del usuario (KAN-143).
	if changeCredentials {
		query += `, session_version=session_version+1`
	}
	if _, err := tx.Exec(query+` WHERE organization_id=? AND id=?`, append(args, orgID, userID)...); err != nil {
		return err
	}
	// El cambio de estado va en la misma transacción: si falla (último
	// administrador, rol inactivo) tampoco se guardan los demás campos.
	if changeStatus {
		return setUserActiveLocked(tx, orgID, userID, *r.Active)
	}
	return nil
}

// lockTouchableUser toma el candado de la organización y comprueba que el actor
// pueda modificar al usuario con el rol que tiene en ese momento. Lo devuelve.
func lockTouchableUser(tx *sql.Tx, actor *SessionUser, orgID, userID string) (*User, error) {
	if err := lockOrganization(tx, orgID); err != nil {
		return nil, err
	}
	u, err := getUser(tx, orgID, userID)
	if err != nil {
		return nil, err
	}
	return u, ensureCanTouchUser(tx, actor, orgID, u)
}

func (u *User) auditFields() map[string]any {
	return map[string]any{"name": u.Name, "email": u.Email, "role": u.RoleName, "active": u.Active}
}

// withPasswordChange anota en el detalle que cambió la contraseña, sin su valor.
func withPasswordChange(detail map[string]any, changed bool) map[string]any {
	if !changed {
		return detail
	}
	out := maps.Clone(detail)
	out["password"] = true
	return out
}

// SetUserStatus activa o desactiva un usuario.
func SetUserStatus(actor *SessionUser, orgID, userID string, active bool) error {
	// La comprobación y el cambio se serializan con los cambios de rol (KAN-154).
	return withTx(func(tx *sql.Tx) error {
		user, err := lockTouchableUser(tx, actor, orgID, userID)
		if err != nil {
			return err
		}
		if err := setUserActiveLocked(tx, orgID, userID, active); err != nil {
			return err
		}
		return recordAudit(tx, actor, auditEvent{orgID: orgID, action: statusAction(active), entity: auditUsers, id: userID, target: user.Name})
	})
}

// setUserActiveLocked activa o desactiva al usuario dentro de la transacción de
// quien ya tomó lockOrganization. Al activar exige que su rol (el vigente en la
// transacción) sea asignable; al desactivar, que quede otro administrador.
func setUserActiveLocked(tx *sql.Tx, orgID, userID string, active bool) error {
	if active {
		var roleID string
		if err := tx.QueryRow(`SELECT role_id FROM users WHERE organization_id = ? AND id = ? AND deleted_at IS NULL`, orgID, userID).Scan(&roleID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := roleForAssignmentLocked(tx, orgID, roleID); err != nil {
			return err
		}
	} else if err := ensureAdminRemains(tx, orgID, userID, ""); err != nil {
		return err
	}
	// Activar o desactivar también invalida las sesiones ya emitidas (KAN-143): al
	// reactivarlo no reviven las cookies de antes.
	res, err := tx.Exec(`UPDATE users SET active=?, session_version=session_version+1 WHERE organization_id=? AND id=? AND deleted_at IS NULL`, active, orgID, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateProfileRequest — "Configurar perfil" del usuario con sesión.
type UpdateProfileRequest struct {
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	OldPassword *string `json:"oldPassword"`
	NewPassword *string `json:"newPassword"`
}

// ErrWrongPassword — la contraseña actual que mandó el usuario no coincide. Es un
// ValidationError (400) pero identificable con errors.Is: el handler la cuenta
// en el limitador de intentos (KAN-165).
var ErrWrongPassword error = &ValidationError{Msg: "La contraseña actual es incorrecta."}

// ErrSessionRevoked — la sesión dejó de valer mientras se atendía la petición
// (otro cambio de contraseña, logout, baja). El handler responde 401.
var ErrSessionRevoked = errors.New("la sesión ya no es válida")

// maxProfileNameLen — largo máximo del nombre (la columna es VARCHAR(150)).
const maxProfileNameLen = 150

// UpdateProfile cambia nombre, email y (si viene) la contraseña del usuario con
// sesión, y devuelve la versión de sesiones que queda vigente. Cambiar el email o
// la contraseña exige la contraseña actual y sube esa versión: las demás sesiones
// caen y el handler renueva la actual. Todo cambio exige que la versión siga
// siendo la de la sesión que lo pide, para no deshacer uno simultáneo.
func UpdateProfile(session *SessionUser, r UpdateProfileRequest) (int64, error) {
	name := strings.TrimSpace(r.Name)
	email := strings.ToLower(strings.TrimSpace(r.Email))
	if name == "" || email == "" || !IsEmail(email) || runeLen(email) > MaxEmailLen {
		return 0, Invalid("Nombre y un email válido son obligatorios.")
	}
	if runeLen(name) > maxProfileNameLen {
		return 0, Invalid("El nombre no puede tener más de %d caracteres.", maxProfileNameLen)
	}
	if !validPersonName(name) {
		return 0, Invalid("El nombre solo puede tener letras, espacios, puntos, apóstrofes o guiones.")
	}
	newPassword := r.NewPassword != nil && strings.TrimSpace(*r.NewPassword) != ""
	if email == session.Email && !newPassword {
		detail := auditDiff(map[string]any{"name": session.Name}, map[string]any{"name": name})
		return session.SessionVersion, updateOwnUser(session, session.SessionVersion, detail, `name=?`, name)
	}
	// La contraseña actual se comprueba antes de revelar si el correo ya existe.
	if err := checkOwnPassword(session, r.OldPassword, newPassword); err != nil {
		return 0, err
	}
	if email != session.Email {
		if err := ensureEmailAvailable(db.DB, session.OrganizationID, email, session.ID); err != nil {
			return 0, err
		}
	}
	set, args := `name=?, email=?`, []any{name, email}
	if newPassword {
		if err := ValidatePassword(*r.NewPassword); err != nil {
			return 0, err
		}
		hash, err := HashPassword(*r.NewPassword)
		if err != nil {
			return 0, err
		}
		set, args = set+`, password_hash=?`, append(args, hash)
	}
	version := session.SessionVersion + 1
	detail := auditDiff(map[string]any{"name": session.Name, "email": session.Email}, map[string]any{"name": name, "email": email})
	err := updateOwnUser(session, version, withPasswordChange(detail, newPassword), set, args...)
	if IsUniqueViolation(err) {
		return 0, errEmailUnavailable
	}
	return version, err
}

// updateOwnUser guarda los campos de `set` y deja la versión de sesiones en
// newVersion, solo si la sesión que lo pide sigue vigente. detail va a la bitácora.
func updateOwnUser(session *SessionUser, newVersion int64, detail map[string]any, set string, args ...any) error {
	args = append(args, newVersion, session.ID, session.SessionVersion)
	return withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE users SET `+set+`, session_version=? WHERE id=? AND session_version=? AND deleted_at IS NULL`, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrSessionRevoked
		}
		return recordOwnAudit(tx, session, AuditUpdate, detail)
	})
}

// checkOwnPassword exige la contraseña actual del usuario.
func checkOwnPassword(u *SessionUser, oldPassword *string, newPassword bool) error {
	if oldPassword == nil || strings.TrimSpace(*oldPassword) == "" {
		if newPassword {
			return Invalid("Debes ingresar tu contraseña actual para poder cambiarla.")
		}
		return Invalid("Debes ingresar tu contraseña actual para cambiar el correo electrónico.")
	}
	return verifyOwnPassword(u, *oldPassword)
}

// verifyOwnPassword compara la contraseña actual; un fallo queda en la bitácora.
func verifyOwnPassword(u *SessionUser, password string) error {
	var hash string
	if err := db.DB.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, u.ID).Scan(&hash); err != nil {
		return err
	}
	if CheckPassword(password, hash) {
		return nil
	}
	if err := recordOwnAudit(db.DB, u, AuditWrongPassword, nil); err != nil {
		return err
	}
	return ErrWrongPassword
}

// InvalidateSessions sube la versión de sesiones del usuario: todas sus cookies
// ya emitidas (en cualquier dispositivo) dejan de valer. Lo usa el logout.
func InvalidateSessions(u *SessionUser) error {
	return withTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE users SET session_version = session_version + 1 WHERE id = ?`, u.ID); err != nil {
			return err
		}
		return recordOwnAudit(tx, u, AuditLogout, nil)
	})
}

// SessionUser — lo que la app necesita saber del usuario con sesión en cada
// petición (se vuelve a leer de la base, así un cambio de permisos o una
// desactivación aplica de inmediato).
type SessionUser struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	RoleID         string   `json:"roleId"`
	Role           string   `json:"role"`
	Permissions    []string `json:"permissions"`
	OrganizationID string   `json:"organizationId"`
	IsPlatform     bool     `json:"isPlatform"` // su organización es la de plataforma (administra a todas)
	// TwoFactor — tiene activa la verificación en dos pasos; TwoFactorRequired — su
	// cuenta está obligada a usarla (administradores y plataforma).
	TwoFactor         bool `json:"twoFactor"`
	TwoFactorRequired bool `json:"twoFactorRequired"`
	// SessionVersion — users.session_version al cargarlo; LoadUser la compara con la de la
	// cookie para invalidar sesiones viejas. No sale en el JSON.
	SessionVersion int64 `json:"-"`
	// IP de la petición, para la bitácora (la ponen LoadUser y Login). No sale en el JSON.
	IP string `json:"-"`
}

// Can dice si el usuario tiene un permiso. Los permisos Organizations.* solo
// valen en la organización de plataforma: un rol viejo de un taller que los
// tenga queda inerte.
func (u *SessionUser) Can(permission string) bool {
	if u == nil {
		return false
	}
	if IsPlatformPermission(permission) && !u.IsPlatform {
		return false
	}
	return HasPermission(u.Permissions, permission)
}

// IsAdmin dice si el usuario es administrador de su organización (mismo
// criterio que ensureAdminRemains: puede editar usuarios y roles).
func (u *SessionUser) IsAdmin() bool {
	return u != nil && u.Can(UpdateUsers) && u.Can(UpdateRoles)
}

// MissingTwoFactor dice si está obligado a usar la verificación en dos pasos y
// todavía no la configura.
func (u *SessionUser) MissingTwoFactor() bool { return u.TwoFactorRequired && !u.TwoFactor }

// CanAll dice si el usuario tiene TODOS los permisos de la lista (regla de
// escalada: solo se puede otorgar o tocar lo que uno mismo tiene).
func (u *SessionUser) CanAll(perms []string) bool {
	for _, p := range perms {
		if !u.Can(p) {
			return false
		}
	}
	return true
}

// loadSessionUser trae al usuario solo si él, su rol y su organización están activos.
func loadSessionUser(where string, arg any) (*SessionUser, string, error) {
	var u SessionUser
	var hash string
	var perms sql.NullString
	var userActive, roleActive, orgActive bool
	err := db.DB.QueryRow(`
		SELECT u.id, u.name, u.email, u.role_id, r.name, r.permissions,
		       u.organization_id, u.password_hash, u.active, r.active, o.active, o.is_platform, u.session_version, u.totp_secret IS NOT NULL
		FROM users u
		JOIN roles r ON r.id = u.role_id
		JOIN organizations o ON o.id = u.organization_id
		WHERE u.deleted_at IS NULL AND `+where, arg).
		Scan(&u.ID, &u.Name, &u.Email, &u.RoleID, &u.Role, &perms, &u.OrganizationID, &hash, &userActive, &roleActive, &orgActive, &u.IsPlatform, &u.SessionVersion, &u.TwoFactor)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if !userActive || !roleActive || !orgActive {
		return nil, "", ErrNotFound
	}
	u.Permissions = jsonList(perms)
	u.TwoFactorRequired = totpCipher != nil && (u.IsPlatform || u.IsAdmin())
	return &u, hash, nil
}

// GetSessionUser por id (para la sesión).
func GetSessionUser(id string) (*SessionUser, error) {
	if !IsID(id) {
		return nil, ErrNotFound
	}
	u, _, err := loadSessionUser("u.id = ?", id)
	return u, err
}

// Authenticate valida email + contraseña. Devuelve ErrNotFound si no procede.
func Authenticate(email, password string) (*SessionUser, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil, ErrNotFound
	}
	// email_live = ? usa el índice único uq_users_email (KAN-153).
	u, hash, err := loadSessionUser("u.email_live = ?", email)
	// La colación de MySQL ignora acentos: "ána@…" encuentra a "ana@…". Solo
	// vale el correo exacto; si no, se podría entrar con variantes que el límite
	// de intentos cuenta aparte.
	if err == nil && strings.ToLower(u.Email) != email {
		err = ErrNotFound
	}
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Email inexistente o usuario inactivo: se hace igual una comparación
			// bcrypt para que la respuesta tarde lo mismo (evita enumerar correos
			// midiendo el tiempo).
			dummy, hashErr := dummyHash()
			if hashErr != nil {
				return nil, hashErr
			}
			CheckPassword(password, dummy)
		}
		return nil, err
	}
	if !CheckPassword(password, hash) {
		return nil, ErrNotFound
	}
	return u, nil
}

// SeedRootAdmin crea la organización raíz (la de plataforma, is_platform = 1) y
// su super administrador si todavía no hay ninguna organización de plataforma;
// si ya existe no toca nada. El correo sale de SEED_ADMIN_EMAIL (por defecto
// admin@hookrepair.com).
// La contraseña inicial sale de SEED_ADMIN_PASSWORD (debe pasar
// ValidatePassword; si no, la app no arranca). Si falta:
// en producción la app no arranca; fuera de producción se genera una
// contraseña aleatoria que se escribe UNA sola vez en el log.
func SeedRootAdmin() {
	email := seedAdminEmail()
	// Se siembra solo si no hay organización de plataforma: así un cambio de
	// correo de la cuenta raíz no hace que cada arranque cree otra plataforma.
	var exists bool
	if err := db.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM organizations WHERE is_platform = 1)`).Scan(&exists); err != nil {
		log.Printf("Seed: no se pudo revisar el admin: %v", err)
		return
	}
	if exists {
		return
	}
	password := os.Getenv("SEED_ADMIN_PASSWORD")
	generated := false
	switch {
	case password == "" && env.IsProduction():
		log.Fatal("SEED_ADMIN_PASSWORD es obligatorio en producción para crear el super administrador inicial (mínimo 12 caracteres y que no sea de las más usadas).")
	case password == "":
		var err error
		if password, err = randomPassword(); err != nil {
			log.Fatalf("Seed: no se pudo generar la contraseña inicial: %v", err)
		}
		generated = true
	default:
		if err := ValidatePassword(password); err != nil {
			log.Fatalf("SEED_ADMIN_PASSWORD no es válida: %v", err)
		}
	}
	hash, err := HashPassword(password)
	if err != nil {
		log.Printf("Seed: %v", err)
		return
	}
	err = withTx(func(tx *sql.Tx) error {
		orgID, err := insert(tx, `INSERT INTO organizations (name, email, active, is_platform) VALUES ('Hook Technologies', ?, 1, 1)`, email)
		if err != nil {
			return err
		}
		roleID, err := insert(tx, `INSERT INTO roles (organization_id, name, permissions, active, is_protected) VALUES (?, 'Super Administrador', ?, 1, 1)`,
			orgID, toJSON(AllPermissions))
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO users (organization_id, role_id, name, email, password_hash, active)
			VALUES (?, ?, 'Super Admin', ?, ?, 1)`, orgID, roleID, email, hash)
		return err
	})
	if err != nil {
		log.Printf("Seed: no se pudo crear el admin: %v", err)
		return
	}
	if generated {
		log.Printf("Seed: se creó %s con la contraseña generada %s — anótala ahora, no se vuelve a mostrar (cámbiala desde Perfil).", email, password)
		return
	}
	log.Printf("Seed: se creó %s (cambia la contraseña desde Perfil).", email)
}

// randomPassword genera una contraseña de 20 letras y números (sin símbolos ni
// caracteres que se confundan, para que sea fácil de copiar).
func randomPassword() (string, error) {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(buf), nil
}
