package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/securecookie"

	"hook-repair/auth"
	"hook-repair/models"
)

func checkProblem(t *testing.T, r resp, status int, title string) string {
	t.Helper()
	expect(t, "respuesta de error", r, status)
	if contentType := r.Hdr.Get("Content-Type"); contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q: %s", contentType, r)
	}
	var body struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	r.decode(t, &body)
	if body.Type == "" || body.Title != title || body.Status != status || body.Detail == "" {
		t.Fatalf("problema inválido: %s", r)
	}
	return body.Detail
}

func checkMutation(t *testing.T, r resp, status int, id string) string {
	t.Helper()
	expect(t, "respuesta de mutación", r, status)
	var body map[string]string
	r.decode(t, &body)
	if len(body) != 2 || body["message"] == "" || !models.IsID(body["id"]) || (id != "" && body["id"] != id) {
		t.Fatalf("mutación inválida: %s", r)
	}
	return body["id"]
}

func TestAPIRolesListContract(t *testing.T) {
	s := newShop(t)
	platform := s.app.login(t, seedAdminEmail, seedAdminPassword)
	type rolePage struct {
		Items []models.Role `json:"items"`
		Total int64         `json:"total"`
	}
	var tenant, managed rolePage
	local := s.app.do(s.Admin, "GET", s.path("/roles?pageSize=1"), nil)
	crossOrg := s.app.do(platform, "GET", "/api/organizations/"+s.OrgID+"/roles?pageSize=1", nil)
	expect(t, "roles del taller", local, http.StatusOK)
	expect(t, "roles desde plataforma", crossOrg, http.StatusOK)
	local.decode(t, &tenant)
	crossOrg.decode(t, &managed)
	if len(tenant.Items) != 1 || len(managed.Items) != 1 || tenant.Total <= 1 ||
		tenant.Total != managed.Total || tenant.Items[0].ID != managed.Items[0].ID {
		t.Fatalf("páginas de roles inconsistentes: taller %s, plataforma %s", local, crossOrg)
	}

	r := s.app.do(s.Admin, "GET", s.path("/roles/permissions?q=users.&sort=-name&pageSize=1"), nil)
	expect(t, "catálogo de permisos", r, http.StatusOK)
	var permissions models.Page[string]
	r.decode(t, &permissions)
	if permissions.Total != 3 || len(permissions.Items) != 1 || permissions.Items[0] != models.ViewUsers {
		t.Fatalf("página de permisos inválida: %s", r)
	}

	r = s.app.do(s.Admin, "GET", s.path("/roles/permissions?page=100"), nil)
	expect(t, "página vacía de permisos", r, http.StatusOK)
	r.decode(t, &permissions)
	if permissions.Items == nil || len(permissions.Items) != 0 || permissions.Total == 0 {
		t.Fatalf("página vacía inválida: %s", r)
	}
}

func TestAPIProfileProblemContract(t *testing.T) {
	s := newShop(t)
	id, email, user := s.basico(t)
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"JSON inválido", "no es un objeto"},
		{"nombre inválido", perfilBody("012345", email, nil)},
	} {
		t.Run(tc.label, func(t *testing.T) {
			r := s.app.do(user, "PUT", "/api/users/me", tc.body)
			checkProblem(t, r, http.StatusBadRequest, "Solicitud inválida")
		})
	}
	checkMutation(t, s.app.do(user, "PUT", "/api/users/me", perfilBody("Nombre Nuevo", email, nil)), http.StatusOK, id)

	checkProblem(t, s.app.do(nil, "PUT", "/api/users/me", nil), http.StatusUnauthorized, "Sesión no autorizada")
	checkProblem(t, s.app.do(nil, "GET", "/api", nil), http.StatusNotFound, "No encontrado")
	checkProblem(t, s.app.do(nil, "DELETE", "/api/users/me", nil), http.StatusMethodNotAllowed, "Método no permitido")
}

func TestAPIUserMutationContract(t *testing.T) {
	s := newShop(t)
	platform := s.app.login(t, seedAdminEmail, seedAdminPassword)
	collection := "/api/organizations/" + s.OrgID + "/users"
	body := map[string]any{
		"name": "Usuario Nuevo", "email": "usuario" + unique() + "@ejemplo.com",
		"password": testPassword, "roleId": s.roles["Cajero"].ID,
	}
	id := checkMutation(t, s.app.do(platform, "POST", collection, body), http.StatusCreated, "")
	path := s.path("/users/" + id)
	checkMutation(t, s.app.do(s.Admin, "PATCH", path+"/status", map[string]bool{"active": false}), http.StatusOK, id)
	checkMutation(t, s.app.do(platform, "PATCH", collection+"/"+id+"/status", map[string]bool{"active": true}), http.StatusOK, id)
	checkMutation(t, s.app.do(platform, "DELETE", collection+"/"+id, nil), http.StatusOK, id)
}

type failingSessionEncoder struct{ securecookie.Codec }

func (failingSessionEncoder) Encode(string, any) (string, error) {
	return "", errors.New("no se pudo codificar la cookie de prueba")
}

func TestAPIReportsSessionRenewalFailure(t *testing.T) {
	s := newShop(t)
	_, email, user := s.basico(t)
	codecs := auth.Store.Codecs
	auth.Store.Codecs = []securecookie.Codec{failingSessionEncoder{codecs[0]}}
	defer func() { auth.Store.Codecs = codecs }()

	r := s.app.do(user, "PUT", "/api/users/me", map[string]string{
		"name": "Nombre Nuevo", "email": email, "oldPassword": testPassword, "newPassword": "Nueva-Clave-987",
	})
	detail := checkProblem(t, r, http.StatusInternalServerError, "Error interno del servidor")
	if !strings.Contains(detail, "Los cambios se guardaron") || !strings.Contains(detail, "iniciar sesión") {
		t.Fatalf("el detalle debe indicar el resultado y cómo recuperar la sesión: %q", detail)
	}
	expect(t, "cookie anterior", resp{Code: s.app.meStatus(user)}, http.StatusUnauthorized)
}
