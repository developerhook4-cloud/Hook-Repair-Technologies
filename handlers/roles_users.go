package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

func orgOf(c *gin.Context) string { return currentUser(c).OrganizationID }

// ── Roles: /api/:orgId/roles ───────────────────────────────────────────

// ListRoles — GET.
func ListRoles(c *gin.Context) {
	listResponse(c, "role", func(opts models.ListOptions) (models.Page[models.Role], error) {
		return models.GetRoles(orgOf(c), opts)
	})
}

// GetRole — GET /:roleId
func GetRole(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	r, err := models.GetRole(orgOf(c), id)
	if err != nil {
		respondError(c, err, "role")
		return
	}
	c.JSON(http.StatusOK, r)
}

// CreateRole — POST
func CreateRole(c *gin.Context) {
	var in models.SaveRoleRequest
	if !bindJSON(c, &in) {
		return
	}
	r, err := models.CreateRole(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "role")
		return
	}
	mutation(c, http.StatusCreated, r.ID, "Rol creado correctamente.")
}

// UpdateRole — PUT /:roleId
func UpdateRole(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var in models.SaveRoleRequest
	if !bindJSON(c, &in) {
		return
	}
	r, err := models.UpdateRole(currentUser(c), orgOf(c), id, in)
	if err != nil {
		respondError(c, err, "role")
		return
	}
	mutation(c, http.StatusOK, r.ID, "Rol actualizado correctamente.")
}

// UpdateRoleStatus — PATCH /:roleId/status
func UpdateRoleStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	active, ok := statusFromRequest(c, false)
	if !ok {
		return
	}
	if err := models.SetRoleStatus(currentUser(c), orgOf(c), id, active); err != nil {
		respondError(c, err, "role")
		return
	}
	mutation(c, http.StatusOK, id, "Estado del rol actualizado correctamente.")
}

// ListPermissions — GET /permissions
func ListPermissions(c *gin.Context) {
	// Organizations.* solo existe en la organización de plataforma.
	if !currentUser(c).IsPlatform {
		c.JSON(http.StatusOK, models.WithoutPlatformPermissions(models.AllPermissions))
		return
	}
	c.JSON(http.StatusOK, models.AllPermissions)
}

// ── Usuarios (empleados): /api/:orgId/users ────────────────────────────

// ListUsers — GET
func ListUsers(c *gin.Context) {
	listResponse(c, "user", func(opts models.ListOptions) (models.Page[models.User], error) {
		return models.GetUsers(orgOf(c), opts)
	})
}

// GetUser — GET /:id
func GetUser(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	u, err := models.GetUser(orgOf(c), id)
	if err != nil {
		respondError(c, err, "user")
		return
	}
	c.JSON(http.StatusOK, u)
}

// CreateUser — POST
func CreateUser(c *gin.Context) {
	var in models.SaveUserRequest
	if !bindJSON(c, &in) {
		return
	}
	u, err := models.CreateUser(currentUser(c), orgOf(c), in)
	if err != nil {
		respondError(c, err, "user")
		return
	}
	c.JSON(http.StatusCreated, u)
}

// UpdateUser — PUT /:id (si trae "active" también cambia el estado).
func UpdateUser(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var in models.SaveUserRequest
	if !bindJSON(c, &in) {
		return
	}
	// Misma regla que el PATCH .../status: nadie se desactiva a sí mismo (KAN-145).
	if in.Active != nil && !*in.Active && id == currentUser(c).ID {
		problem(c, http.StatusBadRequest, "Invalid user", "No puedes desactivar tu propio usuario.")
		return
	}
	// Cambiar "active" por este PUT pide el mismo permiso que el PATCH .../status.
	if !requireActiveChangePermission(c, orgOf(c), id, in.Active, models.DeleteUsers) {
		return
	}
	u, err := models.UpdateUser(currentUser(c), orgOf(c), id, in)
	if err != nil {
		respondError(c, err, "user")
		return
	}
	if in.Active != nil && *in.Active != u.Active {
		if err := models.SetUserStatus(currentUser(c), orgOf(c), id, *in.Active); err != nil {
			respondError(c, err, "user")
			return
		}
		u, _ = models.GetUser(orgOf(c), id)
	}
	// Si el usuario cambió su PROPIA contraseña, la versión de sesiones subió: se
	// vuelve a guardar la sesión actual para no sacarlo (KAN-143).
	if strings.TrimSpace(in.Password) != "" {
		keepSession(c, id)
	}
	c.JSON(http.StatusOK, u)
}

// requireActiveChangePermission responde 403 si la petición cambia el estado
// (active) del usuario y quien actúa no tiene el permiso `permission` (el mismo
// que pide el PATCH .../status). Si manda el estado que ya tiene, no cambia nada
// y no se exige. Devuelve false cuando ya respondió.
func requireActiveChangePermission(c *gin.Context, orgID, userID string, active *bool, permission string) bool {
	if active == nil {
		return true
	}
	current, err := models.GetUser(orgID, userID)
	if err != nil {
		respondError(c, err, "user")
		return false
	}
	if *active != current.Active && !currentUser(c).Can(permission) {
		problem(c, http.StatusForbidden, "Forbidden", "No tienes permiso para activar o desactivar usuarios.")
		return false
	}
	return true
}

// UpdateUserStatus — PATCH /:id/status
func UpdateUserStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	active, ok := statusFromRequest(c, false)
	if !ok {
		return
	}
	if id == currentUser(c).ID && !active {
		problem(c, http.StatusBadRequest, "Invalid user", "No puedes desactivar tu propio usuario.")
		return
	}
	if err := models.SetUserStatus(currentUser(c), orgOf(c), id, active); err != nil {
		respondError(c, err, "user")
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateProfile — PUT /api/users/me
func UpdateProfile(c *gin.Context) {
	var in models.UpdateProfileRequest
	if !bindJSON(c, &in) {
		return
	}
	// La contraseña actual se comprueba al cambiar email o contraseña: los
	// intentos fallidos cuentan en el mismo limitador que el login (KAN-165).
	ip, email := c.ClientIP(), normalizeLoginEmail(currentUser(c).Email)
	changesCredentials := normalizeLoginEmail(in.Email) != email || (in.NewPassword != nil && *in.NewPassword != "")
	if changesCredentials && loginBlocked(ip, email) {
		tooManyLogins(c)
		return
	}
	if err := models.UpdateProfile(currentUser(c).ID, in); err != nil {
		if err == models.ErrWrongPassword {
			loginFailed(ip, email)
		}
		if ve, ok := err.(*models.ValidationError); ok {
			c.JSON(http.StatusBadRequest, gin.H{"message": ve.Msg})
			return
		}
		respondError(c, err, "profile")
		return
	}
	// Cambiar el email o la contraseña sube la versión de sesiones (las demás caen);
	// esta se vuelve a guardar con la versión nueva para no sacar al usuario.
	keepSession(c, currentUser(c).ID)
	c.JSON(http.StatusOK, gin.H{"message": "Perfil actualizado exitosamente."})
}
