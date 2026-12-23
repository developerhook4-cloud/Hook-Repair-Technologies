package main

import (
	"net/http"
	"testing"

	"hook-repair/db"
	"hook-repair/models"
)

// Pruebas de los hallazgos de la auditoría del 4-dic: atomicidad del PUT de
// usuario (H-6), nombre del perfil (H-4), teléfonos legados (H-5), correo
// reservado en el perfil (H-9) y sesiones al cambiar el email (H-13).

func nombreDeUsuario(t *testing.T, id string) string {
	t.Helper()
	var name string
	if err := db.DB.QueryRow(`SELECT name FROM users WHERE id = ?`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestPutUsuarioQueDesactivaAlUltimoAdminNoGuardaElNombre(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	adminID := s.adminUserID(t)
	antes := nombreDeUsuario(t, adminID)

	r := s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID+"/users/"+adminID,
		map[string]any{"name": "Nombre Nuevo", "email": s.Email, "active": false})
	expect(t, "desactivar al último admin con cambio de nombre", r, http.StatusConflict)

	if got := nombreDeUsuario(t, adminID); got != antes {
		t.Fatalf("el nombre cambió pese al error: %q (antes %q)", got, antes)
	}
}

func TestPutUsuarioCambiaNombreYEstadoEnUnSoloPaso(t *testing.T) {
	s := newShop(t)
	id, email, c := s.basico(t)

	r := s.app.do(s.Admin, "PUT", s.path("/users/"+id),
		map[string]any{"name": "Nombre Nuevo", "email": email, "active": false})
	expect(t, "editar y desactivar", r, http.StatusOK)

	if got := nombreDeUsuario(t, id); got != "Nombre Nuevo" {
		t.Errorf("nombre = %q", got)
	}
	expect(t, "sesión del desactivado", resp{Code: s.app.meStatus(c)}, http.StatusUnauthorized)
	r = s.app.do(s.Admin, "GET", s.path("/users/"+id), nil)
	expect(t, "leer usuario actualizado", r, http.StatusOK)
	var u models.User
	r.decode(t, &u)
	if u.Active {
		t.Error("la respuesta debería mostrar al usuario inactivo")
	}
}

func TestPerfilRechazaNombreConEtiquetas(t *testing.T) {
	s := newShop(t)
	_, email, c := s.basico(t)
	r := s.app.do(c, "PUT", "/api/users/me", perfilBody("<script>alert(1)</script>", email, nil))
	expect(t, "nombre con <script>", r, http.StatusBadRequest)
}

func TestPerfilNoPermiteElCorreoRaizReservado(t *testing.T) {
	s := newShop(t)
	_, _, c := s.basico(t)
	// Se mueve la cuenta raíz de correo para que el reservado quede libre: la
	// regla debe seguir negándolo fuera de la organización de plataforma.
	movido := "movido" + unique() + "@ejemplo.com"
	var raizID string
	if err := db.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, seedAdminEmail).Scan(&raizID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec(`UPDATE users SET email = ? WHERE id = ?`, movido, raizID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Si la regla fallara y alguien tomó el correo, se le quita para no
		// dejar sin cuenta raíz a las demás pruebas.
		if _, err := db.DB.Exec(`UPDATE users SET email = CONCAT('ocupado', id, '@ejemplo.com') WHERE email = ?`, seedAdminEmail); err != nil {
			t.Error(err)
		}
		if _, err := db.DB.Exec(`UPDATE users SET email = ? WHERE id = ?`, seedAdminEmail, raizID); err != nil {
			t.Error(err)
		}
	})
	ok := testPassword
	r := s.app.do(c, "PUT", "/api/users/me", perfilBody("Persona", seedAdminEmail, &ok))
	expect(t, "correo raíz reservado", r, http.StatusConflict)
}

func TestAdminCambiaEmailDeEmpleadoInvalidaSusSesiones(t *testing.T) {
	s := newShop(t)
	id, _, old := s.basico(t)
	nuevo := "nuevo" + unique() + "@ejemplo.com"
	expect(t, "admin cambia email",
		s.app.do(s.Admin, "PUT", s.path("/users/"+id), map[string]any{"name": "Empleado", "email": nuevo}), http.StatusOK)
	expect(t, "cookie vieja del empleado", resp{Code: s.app.meStatus(old)}, http.StatusUnauthorized)
}

// ── H-5: teléfonos legados ──────────────────────────────────────────────

// legarTelefono simula un teléfono de antes de la regla de 10 dígitos.
func legarTelefono(t *testing.T, owner, table, id, number string) {
	t.Helper()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE ` + table + ` SET phone1 = ?, phone2 = NULL WHERE id = ?`, []any{number, id}},
		{`UPDATE phones SET number = ? WHERE owner_type = ? AND owner_id = ? AND deleted_at IS NULL`, []any{number, owner, id}},
	} {
		if _, err := db.DB.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEditarClienteConTelefonoLegadoNoExigeDiezDigitos(t *testing.T) {
	s := newShop(t)
	id := s.create(t, "/clients", map[string]any{"name": "Cli " + unique(), "phone1": "6621111111"})
	legarTelefono(t, "customer", "customers", id, "12345")

	body := func(name, number string) map[string]any {
		return map[string]any{"name": name, "phones": []phoneBody{ph("fijo", number, true)}}
	}
	expect(t, "mismo teléfono legado", s.app.do(s.Admin, "PUT", s.path("/clients/"+id), body("Cliente Editado", "12345")), http.StatusOK)
	expect(t, "teléfono legado cambiado", s.app.do(s.Admin, "PUT", s.path("/clients/"+id), body("Cliente Editado", "54321")), http.StatusBadRequest)
	expect(t, "alta con teléfono corto", s.app.do(s.Admin, "POST", s.path("/clients"), map[string]any{"name": "Otro " + unique(), "phone1": "12345"}), http.StatusBadRequest)
}

func TestEditarOrganizacionConTelefonoLegadoNoExigeDiezDigitos(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	org, err := models.GetOrganization(s.OrgID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec(`UPDATE phones SET deleted_at = UTC_TIMESTAMP() WHERE owner_type = 'organization' AND owner_id = ? AND deleted_at IS NULL`, s.OrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec(`INSERT INTO phones (organization_id, owner_type, owner_id, kind, number, is_primary, position)
		VALUES (?, 'organization', ?, 'fijo', '12345', 1, 0)`, s.OrgID, s.OrgID); err != nil {
		t.Fatal(err)
	}
	body := func(number string) map[string]any {
		return map[string]any{"name": org.Name, "email": org.Email, "phones": []phoneBody{ph("fijo", number, true)}}
	}
	expect(t, "mismo teléfono legado", s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID, body("12345")), http.StatusOK)
	expect(t, "teléfono legado cambiado", s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID, body("54321")), http.StatusBadRequest)
}
