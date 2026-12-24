package main

import (
	"database/sql"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"hook-repair/db"
	"hook-repair/models"
)

// Cuentas y sesiones: cambios sobre el propio usuario, revocación de sesiones,
// comprobaciones bajo el candado de la organización y límite de intentos.

const otraPassword = "Nueva-Clave-987"

// trasConfirmar ejecuta change en una transacción abierta, lanza la petición,
// espera a que quede detenida por esos candados y solo entonces confirma. Así la
// petición decide con datos leídos antes o después del cambio, sin azar.
func trasConfirmar(t *testing.T, change func(tx *sql.Tx) error, request func() resp) resp {
	t.Helper()
	tx, err := db.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		t.Fatal(err)
	}
	done := make(chan resp, 1)
	go func() { done <- request() }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := db.DB.QueryRow(`SELECT COUNT(*) FROM performance_schema.data_locks
			WHERE LOCK_STATUS = 'WAITING' AND OBJECT_SCHEMA = DATABASE()`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("la petición no llegó a esperar el candado")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// cambioConOrganizacion toma el candado de la organización y ejecuta el UPDATE.
func (s *shop) cambioConOrganizacion(query string, args ...any) func(tx *sql.Tx) error {
	return func(tx *sql.Tx) error {
		var id string
		if err := tx.QueryRow(`SELECT id FROM organizations WHERE id = ? FOR UPDATE`, s.OrgID).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(query, args...)
		return err
	}
}

// ── El propio usuario ──────────────────────────────────────────────────

func TestCredencialesPropiasSoloDesdePerfil(t *testing.T) {
	s := newShop(t)
	a := s.app
	path := s.path("/users/" + s.adminUserID(t))

	for name, body := range map[string]map[string]any{
		"contraseña": {"name": "Admin", "email": s.Email, "password": otraPassword},
		"correo":     {"name": "Admin", "email": "otro" + unique() + "@ejemplo.com"},
	} {
		r := a.do(s.Admin, "PUT", path, body)
		expect(t, "cambiar "+name+" propio", r, http.StatusBadRequest)
		if !strings.Contains(r.String(), "Perfil") {
			t.Errorf("el mensaje debe mandar a Perfil: %s", r)
		}
	}
	expect(t, "cambiar solo el nombre propio", a.do(s.Admin, "PUT", path, map[string]any{"name": "Otro nombre", "email": s.Email}), http.StatusOK)
	expect(t, "la sesión sigue", resp{Code: a.meStatus(s.Admin)}, http.StatusOK)
	a.login(t, s.Email, testPassword)
}

func TestCredencialesPropiasSoloDesdePerfilEnPlataforma(t *testing.T) {
	a := app(t)
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	var rootID string
	if err := db.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, seedAdminEmail).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	r := a.do(plat, "PUT", "/api/organizations/"+a.platformID+"/users/"+rootID,
		map[string]any{"name": "Super Admin", "email": seedAdminEmail, "password": otraPassword})
	expect(t, "cambiar la contraseña propia", r, http.StatusBadRequest)
	a.login(t, seedAdminEmail, seedAdminPassword)
}

// ── Una sesión revocada no se renueva ──────────────────────────────────

func TestPerfilNoDeshaceUnRestablecimientoSimultaneo(t *testing.T) {
	s := newShop(t)
	a := s.app
	hash, err := models.HashPassword(otraPassword)
	if err != nil {
		t.Fatal(err)
	}
	actual := testPassword
	nueva := "Tercera-Clave-55"
	for name, body := range map[string]func(email string) map[string]any{
		"solo el nombre": func(email string) map[string]any { return perfilBody("Persona", email, nil) },
		"la contraseña": func(email string) map[string]any {
			return map[string]any{"name": "Persona", "email": email, "oldPassword": actual, "newPassword": nueva}
		},
	} {
		t.Run(name, func(t *testing.T) {
			id, email, c := s.basico(t)
			r := trasConfirmar(t, func(tx *sql.Tx) error {
				_, err := tx.Exec(`UPDATE users SET password_hash = ?, session_version = session_version + 1 WHERE id = ?`, hash, id)
				return err
			}, func() resp { return a.do(c, "PUT", "/api/users/me", body(email)) })

			expect(t, "editar perfil con la sesión ya revocada", r, http.StatusUnauthorized)
			if fresh := sessionCookie(r); fresh != nil {
				t.Error("no debe emitirse una cookie nueva para una sesión revocada")
			}
			expect(t, "cookie anterior", resp{Code: a.meStatus(c)}, http.StatusUnauthorized)
			a.login(t, email, otraPassword) // la contraseña restablecida sigue vigente
		})
	}
}

func TestEditarSoloElNombreNoReemiteLaCookie(t *testing.T) {
	s := newShop(t)
	_, email, c := s.basico(t)
	r := s.app.do(c, "PUT", "/api/users/me", perfilBody("Persona", email, nil))
	expect(t, "editar nombre", r, http.StatusOK)
	if sessionCookie(r) != nil {
		t.Error("cambiar solo el nombre no debe reemitir la cookie")
	}
}

// ── Comprobaciones bajo el candado ─────────────────────────────────────

func TestPrivilegiosSeCompruebanConElRolVigente(t *testing.T) {
	s := newShop(t)
	a := s.app
	rrhh := s.newRole(t, "RRHH", models.ViewUsers, models.UpdateUsers, models.DeleteUsers, models.ViewRoles)
	_, _, actor := s.newUser(t, rrhh)

	requests := map[string]func(id, email string) resp{
		"editar": func(id, email string) resp {
			return a.do(actor, "PUT", s.path("/users/"+id), map[string]any{"name": "Persona", "email": email, "password": otraPassword})
		},
		"desactivar": func(id, _ string) resp {
			return a.do(actor, "PATCH", s.path("/users/"+id+"/status"), map[string]any{"active": false})
		},
		"eliminar": func(id, _ string) resp { return a.do(actor, "DELETE", s.path("/users/"+id), nil) },
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			id, email, _ := s.newUser(t, rrhh)
			// Mientras la petición espera, otro administrador asciende al usuario.
			r := trasConfirmar(t,
				s.cambioConOrganizacion(`UPDATE users SET role_id = ? WHERE id = ?`, s.roles["Administrador"].ID, id),
				func() resp { return request(id, email) })
			expect(t, name+" a quien ya es Administrador", r, http.StatusForbidden)
			a.login(t, email, testPassword)
		})
	}
}

func TestRolSeCompruebaConSusPermisosVigentes(t *testing.T) {
	s := newShop(t)
	a := s.app
	gestor := s.newRole(t, "Gestor", models.ViewRoles, models.UpdateRoles, models.DeleteRoles)
	_, _, actor := s.newUser(t, gestor)

	requests := map[string]func(id string) resp{
		"editar": func(id string) resp {
			return a.do(actor, "PUT", s.path("/roles/"+id), map[string]any{"name": "Rol" + unique(), "permissions": []string{models.ViewRoles}})
		},
		"reactivar": func(id string) resp {
			return a.do(actor, "PATCH", s.path("/roles/"+id+"/status"), map[string]any{"active": true})
		},
		"eliminar": func(id string) resp { return a.do(actor, "DELETE", s.path("/roles/"+id), nil) },
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			id := s.newRole(t, "Simple", models.ViewRoles)
			r := trasConfirmar(t,
				s.cambioConOrganizacion(`UPDATE roles SET permissions = '["Users.Update"]' WHERE id = ?`, id),
				func() resp { return request(id) })
			expect(t, name+" un rol que ya tiene más permisos", r, http.StatusForbidden)
		})
	}
}

func TestReactivarPorPutExigePermisoConElEstadoVigente(t *testing.T) {
	s := newShop(t)
	a := s.app
	editor := s.newRole(t, "Editor", models.ViewUsers, models.UpdateUsers)
	_, _, actor := s.newUser(t, editor)
	id, email, _ := s.newUser(t, editor)

	r := trasConfirmar(t,
		s.cambioConOrganizacion(`UPDATE users SET active = 0 WHERE id = ?`, id),
		func() resp {
			return a.do(actor, "PUT", s.path("/users/"+id), map[string]any{"name": "Persona", "email": email, "active": true})
		})
	expect(t, "reactivar sin Users.Delete", r, http.StatusForbidden)
}

// ── Login ──────────────────────────────────────────────────────────────

func TestLoginExigeElCorreoExacto(t *testing.T) {
	s := newShop(t)
	_, email, _ := s.basico(t)
	parecido := strings.Replace(email, "user", "usér", 1)
	if rec := s.app.loginRaw("198.51.100.30", parecido, testPassword); rec.Code != http.StatusUnauthorized {
		t.Errorf("correo con otro acento: %d, quiero 401", rec.Code)
	}
	if rec := s.app.loginRaw("198.51.100.30", " "+strings.ToUpper(email)+" ", testPassword); rec.Code != http.StatusOK {
		t.Errorf("correo en mayúsculas y con espacios: %d, quiero 200", rec.Code)
	}
}

func TestElFormularioDeLoginNoPonePasswordEnLaURL(t *testing.T) {
	r := app(t).do(nil, "GET", "/login", nil)
	expect(t, "GET /login", r, http.StatusOK)
	if !strings.Contains(string(r.Body), `<form id="loginForm" method="post"`) {
		t.Error("el formulario de login debe usar method=\"post\"")
	}
}

func TestLimiteDeLoginEnParalelo(t *testing.T) {
	s := newShop(t)
	_, email, _ := s.basico(t)
	const intentos, limite = 15, 5
	codes := make([]int, intentos)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = s.app.loginRaw("198.51.100.31", email, "mala").Code
		}()
	}
	wg.Wait()
	revisados := 0
	for _, code := range codes {
		switch code {
		case http.StatusUnauthorized:
			revisados++
		case http.StatusTooManyRequests:
		default:
			t.Errorf("código inesperado: %d", code)
		}
	}
	if revisados != limite {
		t.Errorf("se revisaron %d contraseñas a la vez, quiero %d", revisados, limite)
	}
}

// ── Valores fuera de rango ─────────────────────────────────────────────

func TestValoresFueraDeRangoDan400(t *testing.T) {
	s := newShop(t)
	for name, extra := range map[string]map[string]any{
		"stock mínimo":     {"stockWarning": 3_000_000_000},
		"punto de reorden": {"minimumReorderPoint": 3_000_000_000},
		"costo":            {"price": 1e17},
		"precio general":   {"generalSalePrice": 1e17},
	} {
		expect(t, name, s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, extra)), http.StatusBadRequest)
	}

	people := func(n, length int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = strings.Repeat("a", length)
		}
		return out
	}
	client := func(authorized []string) resp {
		return s.app.do(s.Admin, "POST", s.path("/clients"), map[string]any{
			"name": "Cliente " + letters(unique()), "customerType": "public", "phone1": "6441234567", "authorizedPeople": authorized})
	}
	expect(t, "20 personas de 150", client(people(20, 150)), http.StatusCreated)
	expect(t, "21 personas", client(people(21, 10)), http.StatusBadRequest)
	expect(t, "persona de 151", client(people(1, 151)), http.StatusBadRequest)
}
