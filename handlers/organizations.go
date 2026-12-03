package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

// ── /api/organizations (vista de plataforma: todas las organizaciones) ──

// ListOrganizations — GET /api/organizations
func ListOrganizations(c *gin.Context) {
	listResponse(c, "organization", func(opts models.ListOptions) (models.Page[models.Organization], error) {
		return models.GetAllOrganizations(opts)
	})
}

// GetOrganization — GET /api/organizations/:id
func GetOrganization(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	o, err := models.GetOrganization(id)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusOK, o)
}

// CreateOrganization — POST /api/organizations (crea también sus roles por defecto).
func CreateOrganization(c *gin.Context) {
	var in models.SaveOrganizationRequest
	if !bindJSON(c, &in) {
		return
	}
	o, err := models.CreateOrganization(in)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusCreated, o)
}

// UpdateOrganization — PUT /api/organizations/:id
func UpdateOrganization(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var in models.SaveOrganizationRequest
	if !bindJSON(c, &in) {
		return
	}
	o, err := models.UpdateOrganization(id, in)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusOK, o)
}

// UpdateOrganizationStatus — PATCH /api/organizations/:id/status
func UpdateOrganizationStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	active, ok := statusFromRequest(c, false)
	if !ok {
		return
	}
	o, err := models.SetOrganizationStatus(id, active)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusOK, o)
}

// ListOrganizationUsers — GET /api/organizations/:id/users
func ListOrganizationUsers(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	if _, err := models.GetOrganization(id); err != nil {
		respondError(c, err, "organization")
		return
	}
	listResponse(c, "user", func(opts models.ListOptions) (models.Page[models.User], error) {
		return models.GetUsers(id, opts)
	})
}

// ListOrganizationRoles — GET /api/organizations/:id/roles
// Los roles de esa organización (para elegir el rol de sus usuarios).
func ListOrganizationRoles(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	if _, err := models.GetOrganization(id); err != nil {
		respondError(c, err, "organization")
		return
	}
	listResponse(c, "role", func(opts models.ListOptions) (models.Page[models.Role], error) {
		return models.GetRoles(id, opts)
	})
}

// CreateOrganizationUser — POST /api/organizations/:id/users
// Exige roleId (debe ser un rol de esa organización): ya no se asigna un rol por defecto.
func CreateOrganizationUser(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	if _, err := models.GetOrganization(id); err != nil {
		respondError(c, err, "organization")
		return
	}
	var in models.SaveUserRequest
	if !bindJSON(c, &in) {
		return
	}
	if _, err := models.CreateUser(currentUser(c), id, in); err != nil {
		respondError(c, err, "user")
		return
	}
	c.Status(http.StatusNoContent)
}

// UpdateOrganizationUser — PUT /api/organizations/:id/users/:userId
// (roleId opcional: cambia el rol, que debe ser de esa organización).
func UpdateOrganizationUser(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	userID, ok := idParam(c, "userId")
	if !ok {
		return
	}
	var in models.SaveUserRequest
	if !bindJSON(c, &in) {
		return
	}
	// Se revisa antes de cambiar nada: nadie se desactiva a sí mismo (KAN-145).
	if in.Active != nil && !*in.Active && userID == currentUser(c).ID {
		problem(c, http.StatusBadRequest, "Invalid user", "No puedes desactivar tu propio usuario.")
		return
	}
	if !requireActiveChangePermission(c, id, userID, in.Active, models.DeleteOrganizations) {
		return
	}
	u, err := models.UpdateUser(currentUser(c), id, userID, in)
	if err != nil {
		respondError(c, err, "user")
		return
	}
	if in.Active != nil && *in.Active != u.Active {
		if err := models.SetUserStatus(currentUser(c), id, userID, *in.Active); err != nil {
			respondError(c, err, "user")
			return
		}
	}
	// Si el usuario editado es quien tiene la sesión y cambió su contraseña, se
	// vuelve a guardar la sesión actual con la versión nueva (KAN-143).
	if strings.TrimSpace(in.Password) != "" {
		keepSession(c, userID)
	}
	c.Status(http.StatusNoContent)
}

// UpdateOrganizationUserStatus — PATCH /api/organizations/:id/users/:userId/status
func UpdateOrganizationUserStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	userID, ok := idParam(c, "userId")
	if !ok {
		return
	}
	active, ok := statusFromRequest(c, false)
	if !ok {
		return
	}
	// Misma regla que en las rutas de cada taller: nadie se desactiva a sí mismo.
	if !active && userID == currentUser(c).ID {
		problem(c, http.StatusBadRequest, "Invalid user", "No puedes desactivar tu propio usuario.")
		return
	}
	if err := models.SetUserStatus(currentUser(c), id, userID, active); err != nil {
		respondError(c, err, "user")
		return
	}
	c.Status(http.StatusNoContent)
}

// ── /api/organizations/mine (la organización del usuario con sesión) ──

// GetMyOrganization — GET /api/organizations/mine
func GetMyOrganization(c *gin.Context) {
	o, err := models.GetOrganization(currentUser(c).OrganizationID)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusOK, o)
}

// UpdateMyOrganization — PUT /api/organizations/mine
func UpdateMyOrganization(c *gin.Context) {
	var in models.SaveOrganizationRequest
	if !bindJSON(c, &in) {
		return
	}
	o, err := models.UpdateOrganization(currentUser(c).OrganizationID, in)
	if err != nil {
		respondError(c, err, "organization")
		return
	}
	c.JSON(http.StatusOK, o)
}
