package main

import (
	"net/http"
	"strings"
	"testing"

	"hook-repair/models"
)

// ── KAN-156: cambiar "active" por PUT exige el permiso de desactivar ──

// editorShop arma un taller con un editor (Users.View/Update, con Users.Delete
// solo si se pide) y un usuario objetivo con un rol menor.
func editorShop(t *testing.T, withDelete bool) (s *shop, editor *http.Cookie, targetID, targetEmail string) {
	t.Helper()
	s = newShop(t)
	perms := []string{models.ViewUsers, models.UpdateUsers, models.ViewCatalogs}
	if withDelete {
		perms = append(perms, models.DeleteUsers)
	}
	_, _, editor = s.newUser(t, s.newRole(t, "Editor", perms...))
	targetID, targetEmail, _ = s.newUser(t, s.newRole(t, "Basico", models.ViewCatalogs))
	return s, editor, targetID, targetEmail
}

func userActive(t *testing.T, s *shop, id string) bool {
	t.Helper()
	r := s.app.do(s.Admin, "GET", s.path("/users/"+id), nil)
	expect(t, "GET usuario", r, http.StatusOK)
	var u models.User
	r.decode(t, &u)
	return u.Active
}

func TestPUTActiveSinUsersDeleteDa403(t *testing.T) {
	s, editor, id, email := editorShop(t, false)
	body := map[string]any{"name": "Cambiado", "email": email, "active": false}
	expect(t, "PUT active=false sin Users.Delete", s.app.do(editor, "PUT", s.path("/users/"+id), body), http.StatusForbidden)
	if !userActive(t, s, id) {
		t.Error("el usuario no debía desactivarse")
	}
	// Mandar el mismo estado (active=true) no cambia nada y sí se permite.
	body["active"] = true
	expect(t, "PUT active igual al actual", s.app.do(editor, "PUT", s.path("/users/"+id), body), http.StatusOK)
}

func TestPUTActiveConUsersDeleteOK(t *testing.T) {
	s, editor, id, email := editorShop(t, true)
	body := map[string]any{"name": "Cambiado", "email": email, "active": false}
	expect(t, "PUT active=false con Users.Delete", s.app.do(editor, "PUT", s.path("/users/"+id), body), http.StatusOK)
	if userActive(t, s, id) {
		t.Error("el usuario debía quedar inactivo")
	}
}

func TestPUTOrgUserActiveSinOrganizationsDeleteDa403(t *testing.T) {
	s := newShop(t)
	a := s.app
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	role := platformRole(t, a, plat, models.ViewOrganizations, models.UpdateOrganizations, models.ViewCatalogs)
	editor := platformUser(t, a, plat, role)
	id, email, _ := s.newUser(t, s.newRole(t, "Basico", models.ViewCatalogs))
	path := "/api/organizations/" + s.OrgID + "/users/" + id

	expect(t, "PUT org user active=false sin Organizations.Delete",
		a.do(editor, "PUT", path, map[string]any{"name": "X", "email": email, "active": false}), http.StatusForbidden)
	if !userActive(t, s, id) {
		t.Error("el usuario no debía desactivarse")
	}
	expect(t, "PUT org user sin cambiar active",
		a.do(editor, "PUT", path, map[string]any{"name": "X", "email": email}), http.StatusNoContent)
}

// ── ids canónicos ──────────────────────────────────────────────────────

func TestIDNoCanonicoDa404(t *testing.T) {
	s := newShop(t)
	id := s.adminUserID(t)
	for _, raw := range []string{"0" + id, "00" + id, "+" + id, "%20" + id, id + "%20"} {
		r := s.app.do(s.Admin, "GET", s.path("/users/"+raw), nil)
		expect(t, "GET /users/"+raw, r, http.StatusNotFound)
	}
	expect(t, "GET /users/<id> canónico", s.app.do(s.Admin, "GET", s.path("/users/"+id), nil), http.StatusOK)
}

func TestNoDesactivarseConIDConCeros(t *testing.T) {
	s := newShop(t)
	id := s.adminUserID(t)
	zero := "00" + id
	expect(t, "PATCH propio con ceros",
		s.app.do(s.Admin, "PATCH", s.path("/users/"+zero+"/status"), map[string]any{"active": false}), http.StatusNotFound)
	expect(t, "PUT propio con ceros",
		s.app.do(s.Admin, "PUT", s.path("/users/"+zero), map[string]any{"name": "A", "email": s.Email, "active": false}), http.StatusNotFound)
	expect(t, "PATCH propio canónico",
		s.app.do(s.Admin, "PATCH", s.path("/users/"+id+"/status"), map[string]any{"active": false}), http.StatusBadRequest)
	if !userActive(t, s, id) {
		t.Error("el administrador no debía desactivarse")
	}
}

func TestPlataformaNoSeDesactivaASiMismaPorPATCH(t *testing.T) {
	a := app(t)
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	var me struct{ User models.SessionUser }
	a.do(plat, "GET", "/api/auth/me", nil).decode(t, &me)
	path := "/api/organizations/" + a.platformID + "/users/" + me.User.ID + "/status"
	expect(t, "PATCH plataforma sobre sí misma", a.do(plat, "PATCH", path, map[string]any{"active": false}), http.StatusBadRequest)
	expect(t, "la sesión sigue viva", a.do(plat, "GET", "/api/auth/me", nil), http.StatusOK)
}

// ── Alta de usuarios ───────────────────────────────────────────────────

func TestCrearUsuarioSinRolDa400(t *testing.T) {
	s := newShop(t)
	u := unique()
	body := map[string]any{"name": "Sin rol", "email": "sinrol" + u + "@ejemplo.com", "password": testPassword}
	r := s.app.do(s.Admin, "POST", s.path("/users"), body)
	expect(t, "POST /users sin roleId", r, http.StatusBadRequest)
	if !strings.Contains(string(r.Body), "El rol es obligatorio.") {
		t.Errorf("mensaje inesperado: %s", r)
	}
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	expect(t, "POST org user sin roleId",
		s.app.do(plat, "POST", "/api/organizations/"+s.OrgID+"/users", body), http.StatusBadRequest)
}

func TestCrearUsuarioEmailDeOtraOrgMensajeGenerico(t *testing.T) {
	s, other := newShop(t), newShop(t)
	const generic = "No se pudo usar ese correo electrónico."
	role := other.roles["Cajero"].ID
	r := other.app.do(other.Admin, "POST", other.path("/users"),
		map[string]any{"name": "Dup", "email": s.Email, "password": testPassword, "roleId": role})
	expect(t, "crear con email de otra org", r, http.StatusConflict)
	if !strings.Contains(string(r.Body), generic) || strings.Contains(string(r.Body), "otro usuario") {
		t.Errorf("mensaje no genérico: %s", r)
	}
	id, _, _ := other.newUser(t, role)
	r = other.app.do(other.Admin, "PUT", other.path("/users/"+id),
		map[string]any{"name": "Dup", "email": s.Email, "roleId": role})
	expect(t, "editar con email de otra org", r, http.StatusConflict)
	if !strings.Contains(string(r.Body), generic) {
		t.Errorf("mensaje no genérico: %s", r)
	}
}
