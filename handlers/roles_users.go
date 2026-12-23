package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"hook-repair/auth"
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
	listResponse(c, "permissions", func(opts models.ListOptions) (models.Page[string], error) {
		return models.GetPermissions(currentUser(c).IsPlatform, opts)
	})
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
	mutation(c, http.StatusCreated, u.ID, "Usuario creado correctamente.")
}

// UpdateUser — PUT /:id (si trae "active" también cambia el estado, en la misma
// transacción que los demás campos).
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
		problem(c, http.StatusBadRequest, "No puedes desactivar tu propio usuario.")
		return
	}
	// Cambiar "active" por este PUT pide el mismo permiso que el PATCH .../status.
	u, err := models.UpdateUser(currentUser(c), orgOf(c), id, models.DeleteUsers, in)
	if err != nil {
		respondError(c, err, "user")
		return
	}
	mutation(c, http.StatusOK, u.ID, "Usuario actualizado correctamente.")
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
		problem(c, http.StatusBadRequest, "No puedes desactivar tu propio usuario.")
		return
	}
	if err := models.SetUserStatus(currentUser(c), orgOf(c), id, active); err != nil {
		respondError(c, err, "user")
		return
	}
	mutation(c, http.StatusOK, id, "Estado del usuario actualizado correctamente.")
}

// UpdateProfile — PUT /api/users/me
func UpdateProfile(c *gin.Context) {
	var in models.UpdateProfileRequest
	if !bindJSON(c, &in) {
		return
	}
	// La contraseña actual se comprueba al cambiar email o contraseña: los
	// intentos fallidos cuentan en el mismo limitador que el login (KAN-165).
	u := currentUser(c)
	ip, email := c.ClientIP(), normalizeLoginEmail(u.Email)
	release := func() {}
	if normalizeLoginEmail(in.Email) != email || (in.NewPassword != nil && *in.NewPassword != "") {
		var ok bool
		if release, ok = reserveLogin(ip, email); !ok {
			tooManyLogins(c)
			return
		}
	}
	version, err := models.UpdateProfile(u, in)
	if !errors.Is(err, models.ErrWrongPassword) {
		release()
	}
	if errors.Is(err, models.ErrSessionRevoked) {
		problem(c, http.StatusUnauthorized, "Tu sesión ya no es válida. Vuelve a iniciar sesión.")
		return
	}
	if err != nil {
		respondError(c, err, "profile")
		return
	}
	// Cambiar el email o la contraseña sube la versión de sesiones (las demás caen);
	// esta se guarda con la versión nueva para no sacar al usuario.
	if version != u.SessionVersion {
		if err := auth.Login(c.Writer, c.Request, u.ID, version); err != nil {
			log.Printf("Renovar sesión del usuario %s: %v", u.ID, err)
			problem(c, http.StatusInternalServerError, "Los cambios se guardaron, pero no se pudo renovar la sesión. Vuelve a iniciar sesión.")
			return
		}
	}
	mutation(c, http.StatusOK, u.ID, "Perfil actualizado exitosamente.")
}
