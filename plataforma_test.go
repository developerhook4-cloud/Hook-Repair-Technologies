package main

import (
	"bytes"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"

	"hook-repair/db"
	"hook-repair/models"
)

// platformRole crea (como la raíz) un rol en la organización de plataforma.
func platformRole(t *testing.T, a *testApp, root *http.Cookie, perms ...string) string {
	t.Helper()
	r := a.do(root, "POST", "/api/"+a.platformID+"/roles", map[string]any{"name": "Plat" + unique(), "permissions": perms})
	expect(t, "crear rol de plataforma", r, http.StatusCreated)
	var out struct{ ID string }
	r.decode(t, &out)
	return out.ID
}

// platformUser crea (como la raíz) un usuario de plataforma con ese rol y devuelve su sesión.
func platformUser(t *testing.T, a *testApp, root *http.Cookie, roleID string) *http.Cookie {
	t.Helper()
	email := "plat" + unique() + "@ejemplo.com"
	r := a.do(root, "POST", "/api/"+a.platformID+"/users", map[string]any{"name": "Plat", "email": email, "password": testPassword, "roleId": roleID})
	expect(t, "crear usuario de plataforma", r, http.StatusCreated)
	return a.login(t, email, testPassword)
}

// ── KAN-157: la plataforma no se desactiva ─────────────────────────────

func TestNoSeDesactivaOrganizacionDePlataforma(t *testing.T) {
	s := newShop(t)
	a := s.app
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	r := a.do(plat, "PATCH", "/api/organizations/"+a.platformID+"/status", map[string]any{"active": false})
	expect(t, "desactivar la plataforma", r, http.StatusForbidden)
	if !strings.Contains(string(r.Body), "No se puede desactivar la organización de plataforma.") {
		t.Errorf("mensaje inesperado: %s", r)
	}
	var org models.Organization
	a.do(plat, "GET", "/api/organizations/"+a.platformID, nil).decode(t, &org)
	if !org.Active || !org.IsPlatform {
		t.Errorf("la plataforma debe seguir activa y exponer isPlatform: %+v", org)
	}
	// Un taller sí se desactiva, y no expone isPlatform.
	expect(t, "desactivar un taller", a.do(plat, "PATCH", "/api/organizations/"+s.OrgID+"/status", map[string]any{"active": false}), http.StatusOK)
	a.do(plat, "GET", "/api/organizations/"+s.OrgID, nil).decode(t, &org)
	if org.IsPlatform {
		t.Error("un taller no es de plataforma")
	}
}

// ── Roles protegidos ───────────────────────────────────────────────────

func TestRolProtegidoNoSeEditaNiBorra(t *testing.T) {
	a := app(t)
	root := a.login(t, seedAdminEmail, seedAdminPassword)
	// Otro rol con TODOS los permisos: la escalada no bloquea, solo la protección.
	copyRole := platformRole(t, a, root, models.AllPermissions...)
	actor := platformUser(t, a, root, copyRole)

	var page models.Page[models.Role]
	a.do(root, "GET", "/api/"+a.platformID+"/roles", nil).decode(t, &page)
	protectedID := ""
	for _, ro := range page.Items {
		switch {
		case ro.Name == "Super Administrador":
			protectedID = ro.ID
			if !ro.Protected {
				t.Error("Super Administrador debe salir protected=true")
			}
		case ro.ID == copyRole && ro.Protected:
			t.Error("un rol normal no es protegido")
		}
	}
	if protectedID == "" {
		t.Fatal("no apareció el rol Super Administrador")
	}
	path := "/api/" + a.platformID + "/roles/" + protectedID
	expect(t, "PUT rol protegido", a.do(actor, "PUT", path, map[string]any{"name": "Otro", "permissions": models.AllPermissions}), http.StatusForbidden)
	expect(t, "PATCH rol protegido", a.do(actor, "PATCH", path+"/status", map[string]any{"active": false}), http.StatusForbidden)
	expect(t, "DELETE rol protegido", a.do(actor, "DELETE", path, nil), http.StatusForbidden)
}

func TestNoSeEditaElRolPropio(t *testing.T) {
	s := newShop(t)
	a := s.app
	own := s.roles["Administrador"]
	path := s.path("/roles/" + own.ID)
	expect(t, "PUT rol propio", a.do(s.Admin, "PUT", path, map[string]any{"name": own.Name, "permissions": own.Permissions}), http.StatusForbidden)
	expect(t, "PATCH rol propio", a.do(s.Admin, "PATCH", path+"/status", map[string]any{"active": false}), http.StatusForbidden)
	expect(t, "DELETE rol propio", a.do(s.Admin, "DELETE", path, nil), http.StatusForbidden)
	// Un rol que no es el del actor sigue siendo editable.
	other := s.newRole(t, "Otro", models.ViewCatalogs)
	expect(t, "PUT rol ajeno", a.do(s.Admin, "PUT", s.path("/roles/"+other),
		map[string]any{"name": "Otro" + unique(), "permissions": []string{models.ViewCatalogs}}), http.StatusOK)
}

// ── Seed ───────────────────────────────────────────────────────────────

// withFreshDatabase corre fn sobre una base vacía con el esquema listo.
func withFreshDatabase(t *testing.T, fn func()) {
	t.Helper()
	app(t)
	saved := db.DB
	defer func() { db.DB = saved }()
	if err := newDatabase(); err != nil {
		t.Fatal(err)
	}
	db.EnsureSchema()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	fn()
}

func TestSeedNoDuplicaPlataformaSiCambiaEmailRaiz(t *testing.T) {
	withFreshDatabase(t, func() {
		models.SeedRootAdmin()
		if _, err := db.DB.Exec(`UPDATE users SET email = 'nuevaraiz@ejemplo.com'`); err != nil {
			t.Fatal(err)
		}
		models.SeedRootAdmin() // arranque siguiente
		var orgs, users int
		if err := db.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM organizations WHERE is_platform = 1), (SELECT COUNT(*) FROM users)`).Scan(&orgs, &users); err != nil {
			t.Fatal(err)
		}
		if orgs != 1 || users != 1 {
			t.Errorf("plataformas=%d usuarios=%d, quiero 1 y 1", orgs, users)
		}
	})
}

func TestSeedCreaRolProtegidoYMigracionLoMarca(t *testing.T) {
	withFreshDatabase(t, func() {
		models.SeedRootAdmin()
		count := func() int {
			var n int
			if err := db.DB.QueryRow(`SELECT COUNT(*) FROM roles WHERE is_protected = 1`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		if n := count(); n != 1 {
			t.Fatalf("el seed debe crear 1 rol protegido, hay %d", n)
		}
		// Base anterior: sin la columna ni el marcador, el rol de la raíz se marca.
		for _, q := range []string{`ALTER TABLE roles DROP COLUMN is_protected`, `DELETE FROM app_migrations WHERE name = 'kan-157-rol-protegido'`} {
			if _, err := db.DB.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		db.EnsureSchema()
		db.EnsureSchema() // idempotente
		if n := count(); n != 1 {
			t.Errorf("la migración debe marcar 1 rol, hay %d", n)
		}
	})
}

func TestEmailRaizReservado(t *testing.T) {
	s := newShop(t)
	role := s.roles["Cajero"].ID
	r := s.app.do(s.Admin, "POST", s.path("/users"),
		map[string]any{"name": "Falso", "email": seedAdminEmail, "password": testPassword, "roleId": role})
	expect(t, "crear con el email raíz", r, http.StatusConflict)
	id, _, _ := s.newUser(t, role)
	expect(t, "editar al email raíz", s.app.do(s.Admin, "PUT", s.path("/users/"+id),
		map[string]any{"name": "Falso", "email": seedAdminEmail, "roleId": role}), http.StatusConflict)
	// La raíz de verdad sigue entrando.
	s.app.login(t, seedAdminEmail, seedAdminPassword)
}
