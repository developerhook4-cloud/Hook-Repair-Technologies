package models

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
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
}

const userColumns = `u.id, u.name, u.email, u.role_id, COALESCE(r.name, 'Sin Rol'), u.active`
const userFrom = `users u LEFT JOIN roles r ON r.id = u.role_id`
const userSelect = "SELECT " + userColumns + " FROM " + userFrom

func scanUser(sc interface{ Scan(...any) error }) (*User, error) {
	var u User
	if err := sc.Scan(&u.ID, &u.Name, &u.Email, &u.RoleID, &u.RoleName, &u.Active); err != nil {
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
	u, err := scanUser(db.DB.QueryRow(userSelect+` WHERE u.organization_id = ? AND u.id = ? AND u.deleted_at IS NULL`, orgID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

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
	if r.Email == "" || !IsEmail(r.Email) || runeLen(r.Email) > 255 {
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

func emailTaken(email, exceptID string) (bool, error) {
	var exists bool
	// email_live es el correo solo si no está eliminado: usa el índice único
	// uq_users_email en vez de email + deleted_at (KAN-153).
	err := db.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE email_live = ? AND (? = '' OR id <> ?))`,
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
func ensureEmailAvailable(orgID, email, exceptUserID string) error {
	if email == seedAdminEmail() {
		platform, err := IsPlatformOrganization(orgID)
		if err != nil {
			return err
		}
		if !platform {
			return errEmailUnavailable
		}
	}
	taken, err := emailTaken(email, exceptUserID)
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
	if _, err := GetRole(orgID, r.RoleID); err != nil {
		return nil, Invalid("El rol no pertenece a esta organización.")
	}
	if role, err := GetRole(orgID, r.RoleID); err != nil {
		return nil, err
	} else if err := ensureCanTouchRole(actor, orgID, role); err != nil {
		return nil, err
	}
	if err := ensureEmailAvailable(orgID, r.Email, ""); err != nil {
		return nil, err
	}
	hash, err := HashPassword(r.Password)
	if err != nil {
		return nil, err
	}
	active := true
	if r.Active != nil {
		active = *r.Active
	}
	// El rol se vuelve a comprobar bajo el candado de la organización: DeleteRole
	// toma el mismo candado, así no se asigna un rol que se está eliminando (KAN-154).
	var id string
	err = withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		if _, err := roleForAssignmentLocked(tx, orgID, r.RoleID); err != nil {
			return err
		}
		id, err = insert(tx, `INSERT INTO users (organization_id, role_id, name, email, password_hash, active)
			VALUES (?,?,?,?,?,?)`, orgID, r.RoleID, r.Name, r.Email, hash, active)
		return err
	})
	if err != nil {
		if IsUniqueViolation(err) {
			return nil, errEmailUnavailable
		}
		return nil, err
	}
	return GetUser(orgID, id)
}

// UpdateUser edita nombre, email, rol y (si viene) contraseña.
func UpdateUser(actor *SessionUser, orgID, userID string, r SaveUserRequest) (*User, error) {
	if err := r.normalize(false); err != nil {
		return nil, err
	}
	current, err := GetUser(orgID, userID)
	if err != nil {
		return nil, err
	}
	if err := ensureCanTouchUser(actor, orgID, current); err != nil {
		return nil, err
	}
	roleID := current.RoleID
	if r.RoleID != "" {
		if !IsID(r.RoleID) {
			return nil, Invalid("El rol no es válido.")
		}
		if _, err := GetRole(orgID, r.RoleID); err != nil {
			return nil, Invalid("El rol no pertenece a esta organización.")
		}
		roleID = r.RoleID
	}
	if roleID != current.RoleID {
		role, err := GetRole(orgID, roleID)
		if err != nil {
			return nil, err
		}
		if err := ensureCanTouchRole(actor, orgID, role); err != nil {
			return nil, err
		}
	}
	if err := ensureEmailAvailable(orgID, r.Email, userID); err != nil {
		return nil, err
	}
	query := `UPDATE users SET name=?, email=?`
	args := []any{r.Name, r.Email}
	passwordChanged := strings.TrimSpace(r.Password) != ""
	// Cambiar el correo o la contraseña invalida las sesiones abiertas del usuario (KAN-143).
	if passwordChanged || r.Email != current.Email {
		query += `, session_version=session_version+1`
	}
	if r.RoleID != "" {
		query += `, role_id=?`
		args = append(args, roleID)
	}
	if passwordChanged {
		hash, err := HashPassword(r.Password)
		if err != nil {
			return nil, err
		}
		query += `, password_hash=?`
		args = append(args, hash)
	}
	query += ` WHERE organization_id=? AND id=?`
	args = append(args, orgID, userID)
	changeStatus := r.Active != nil && *r.Active != current.Active
	// Una edición que omite roleId no vuelve a escribir el rol: así no restaura
	// una versión anterior si otro administrador lo cambió mientras tanto.
	err = withTx(func(tx *sql.Tx) error {
		if r.RoleID != "" || changeStatus {
			if err := lockOrganization(tx, orgID); err != nil {
				return err
			}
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
		if _, err := tx.Exec(query, args...); err != nil {
			return err
		}
		// El cambio de estado va en la misma transacción: si falla (último
		// administrador, rol inactivo) tampoco se guardan los demás campos.
		if changeStatus {
			return setUserActiveLocked(tx, orgID, userID, *r.Active)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetUser(orgID, userID)
}

// SetUserStatus activa o desactiva un usuario.
func SetUserStatus(actor *SessionUser, orgID, userID string, active bool) error {
	u, err := GetUser(orgID, userID)
	if err != nil {
		return err
	}
	if err := ensureCanTouchUser(actor, orgID, u); err != nil {
		return err
	}
	// La comprobación y el cambio se serializan con los cambios de rol (KAN-154).
	return withTx(func(tx *sql.Tx) error {
		if err := lockOrganization(tx, orgID); err != nil {
			return err
		}
		return setUserActiveLocked(tx, orgID, userID, active)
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

// maxProfileNameLen — largo máximo del nombre (la columna es VARCHAR(150)).
const maxProfileNameLen = 150

// UpdateProfile cambia nombre, email y (si viene) la contraseña del usuario con
// sesión. Cambiar el email o la contraseña exige la contraseña actual y sube la
// versión de sesiones (las demás sesiones caen; el handler conserva la actual).
func UpdateProfile(userID string, r UpdateProfileRequest) error {
	name := strings.TrimSpace(r.Name)
	email := strings.ToLower(strings.TrimSpace(r.Email))
	if name == "" || email == "" || !IsEmail(email) {
		return Invalid("Nombre y un email válido son obligatorios.")
	}
	if runeLen(name) > maxProfileNameLen {
		return Invalid("El nombre no puede tener más de %d caracteres.", maxProfileNameLen)
	}
	if !validPersonName(name) {
		return Invalid("El nombre solo puede tener letras, espacios, puntos, apóstrofes o guiones.")
	}
	var orgID, currentEmail, hash string
	var active bool
	err := db.DB.QueryRow(`SELECT organization_id, email, password_hash, active FROM users WHERE id = ? AND deleted_at IS NULL`, userID).
		Scan(&orgID, &currentEmail, &hash, &active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return Invalid("Usuario no encontrado o inactivo.")
	}
	if err != nil {
		return err
	}
	emailChanged := currentEmail != email
	newPassword := r.NewPassword != nil && strings.TrimSpace(*r.NewPassword) != ""
	// Cambiar email o contraseña exige la contraseña actual (antes de revelar si
	// el correo nuevo ya existe).
	if emailChanged || newPassword {
		if r.OldPassword == nil || strings.TrimSpace(*r.OldPassword) == "" {
			if newPassword {
				return Invalid("Debes ingresar tu contraseña actual para poder cambiarla.")
			}
			return Invalid("Debes ingresar tu contraseña actual para cambiar el correo electrónico.")
		}
		if !CheckPassword(*r.OldPassword, hash) {
			return ErrWrongPassword
		}
	}
	if emailChanged {
		if err := ensureEmailAvailable(orgID, email, userID); err != nil {
			return err
		}
	}
	newHash := hash
	if newPassword {
		if err := ValidatePassword(*r.NewPassword); err != nil {
			return err
		}
		if newHash, err = HashPassword(*r.NewPassword); err != nil {
			return err
		}
	}
	if emailChanged || newPassword {
		// Cambiar el email o la contraseña invalida las demás sesiones (KAN-143). El handler
		// vuelve a guardar la sesión actual con la versión nueva.
		_, err = db.DB.Exec(`UPDATE users SET name=?, email=?, password_hash=?, session_version=session_version+1 WHERE id=?`, name, email, newHash, userID)
		return err
	}
	_, err = db.DB.Exec(`UPDATE users SET name=?, email=?, password_hash=? WHERE id=?`, name, email, newHash, userID)
	return err
}

// InvalidateSessions sube la versión de sesiones del usuario: todas sus cookies
// ya emitidas (en cualquier dispositivo) dejan de valer. Lo usa el logout.
func InvalidateSessions(userID string) error {
	if !IsID(userID) {
		return ErrNotFound
	}
	_, err := db.DB.Exec(`UPDATE users SET session_version = session_version + 1 WHERE id = ?`, userID)
	return err
}

// SessionVersion devuelve la versión de sesiones vigente del usuario (para
// volver a guardar la sesión actual tras un cambio de contraseña propio).
func SessionVersion(userID string) (int64, error) {
	if !IsID(userID) {
		return 0, ErrNotFound
	}
	var v int64
	err := db.DB.QueryRow(`SELECT session_version FROM users WHERE id = ? AND deleted_at IS NULL`, userID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return v, err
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
	// SessionVersion — users.session_version al cargarlo; LoadUser la compara con la de la
	// cookie para invalidar sesiones viejas. No sale en el JSON.
	SessionVersion int64 `json:"-"`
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
		       u.organization_id, u.password_hash, u.active, r.active, o.active, o.is_platform, u.session_version
		FROM users u
		JOIN roles r ON r.id = u.role_id
		JOIN organizations o ON o.id = u.organization_id
		WHERE u.deleted_at IS NULL AND `+where, arg).
		Scan(&u.ID, &u.Name, &u.Email, &u.RoleID, &u.Role, &perms, &u.OrganizationID, &hash, &userActive, &roleActive, &orgActive, &u.IsPlatform, &u.SessionVersion)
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
// La contraseña inicial sale de SEED_ADMIN_PASSWORD (8–72 caracteres, con al
// menos una letra y un número; si no cumple, la app no arranca). Si falta:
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
		log.Fatal("SEED_ADMIN_PASSWORD es obligatorio en producción para crear el super administrador inicial (8 a 72 caracteres, con al menos una letra y un número).")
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

// randomPassword genera una contraseña de 20 caracteres que cumple la política
// de ValidatePassword (letras y números, sin símbolos para que sea fácil de copiar).
func randomPassword() (string, error) {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 20)
	for {
		raw := make([]byte, len(buf))
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		for i, b := range raw {
			buf[i] = alphabet[int(b)%len(alphabet)]
		}
		if ValidatePassword(string(buf)) == nil {
			return string(buf), nil
		}
	}
}
