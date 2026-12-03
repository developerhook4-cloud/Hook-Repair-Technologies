package main

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"hook-repair/db"
	"hook-repair/models"
)

// ── KAN-154: atomicidad del último administrador y de los roles en uso ──

// rondasCarrera — repeticiones de cada prueba de carrera: sin el candado por
// organización la ventana entre "comprobar" y "actuar" es chica, y varias
// rondas la hacen fallar de forma fiable.
const rondasCarrera = 8

// enParalelo lanza las dos peticiones a la vez (con una barrera) y devuelve sus
// respuestas en el mismo orden.
func enParalelo(a, b func() resp) [2]resp {
	var out [2]resp
	var ready, wg sync.WaitGroup
	start := make(chan struct{})
	ready.Add(2)
	wg.Add(2)
	for i, fn := range []func() resp{a, b} {
		go func() {
			defer wg.Done()
			ready.Done()
			<-start
			out[i] = fn()
		}()
	}
	ready.Wait()
	close(start)
	wg.Wait()
	return out
}

// shopConDosAdmins arma un taller con exactamente dos administradores activos y
// devuelve la sesión de plataforma y los ids de ambos.
func shopConDosAdmins(t *testing.T) (s *shop, plat *http.Cookie, id1, id2 string) {
	t.Helper()
	s = newShop(t)
	plat = s.app.login(t, seedAdminEmail, seedAdminPassword)
	id2, _, _ = s.newUser(t, s.roles["Administrador"].ID)
	return s, plat, s.adminUserID(t), id2
}

func activeAdmins(t *testing.T, s *shop) int {
	t.Helper()
	var n int
	err := db.DB.QueryRow(`SELECT COUNT(*) FROM users u JOIN roles r ON r.id = u.role_id
		WHERE u.organization_id = ? AND u.active = 1 AND u.deleted_at IS NULL
		  AND r.active = 1 AND r.deleted_at IS NULL AND r.name = 'Administrador'`, s.OrgID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func contar(rs [2]resp, code int) int {
	n := 0
	for _, r := range rs {
		if r.Code == code {
			n++
		}
	}
	return n
}

func TestDesactivarALosDosUnicosAdminsALaVezDejaUno(t *testing.T) {
	for i := 0; i < rondasCarrera; i++ {
		s, plat, id1, id2 := shopConDosAdmins(t)
		patch := func(id string) func() resp {
			return func() resp {
				return s.app.do(plat, "PATCH", "/api/organizations/"+s.OrgID+"/users/"+id+"/status", map[string]any{"active": false})
			}
		}
		rs := enParalelo(patch(id1), patch(id2))
		if contar(rs, http.StatusNoContent) != 1 || contar(rs, http.StatusConflict) != 1 {
			t.Fatalf("ronda %d: quiero un 204 y un 409, llegó %s / %s", i, rs[0], rs[1])
		}
		if n := activeAdmins(t, s); n != 1 {
			t.Fatalf("ronda %d: deben quedar 1 administrador activo y hay %d", i, n)
		}
	}
}

func TestEliminarALosDosUnicosAdminsALaVezDejaUno(t *testing.T) {
	for i := 0; i < rondasCarrera; i++ {
		s, plat, id1, id2 := shopConDosAdmins(t)
		del := func(id string) func() resp {
			return func() resp {
				return s.app.do(plat, "DELETE", "/api/organizations/"+s.OrgID+"/users/"+id, nil)
			}
		}
		rs := enParalelo(del(id1), del(id2))
		if contar(rs, http.StatusOK) != 1 || contar(rs, http.StatusConflict) != 1 {
			t.Fatalf("ronda %d: quiero un 200 y un 409, llegó %s / %s", i, rs[0], rs[1])
		}
		if n := activeAdmins(t, s); n != 1 {
			t.Fatalf("ronda %d: deben quedar 1 administrador activo y hay %d", i, n)
		}
	}
}

func TestDegradarALosDosUnicosAdminsALaVezDejaUno(t *testing.T) {
	for i := 0; i < rondasCarrera; i++ {
		s, plat, id1, id2 := shopConDosAdmins(t)
		basico := s.newRole(t, "Basico", models.ViewCatalogs)
		put := func(id string) func() resp {
			return func() resp {
				return s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID+"/users/"+id,
					map[string]any{"name": "Cambiado", "email": "mov" + unique() + "@ejemplo.com", "roleId": basico})
			}
		}
		rs := enParalelo(put(id1), put(id2))
		if contar(rs, http.StatusNoContent) != 1 || contar(rs, http.StatusConflict) != 1 {
			t.Fatalf("ronda %d: quiero un 204 y un 409, llegó %s / %s", i, rs[0], rs[1])
		}
		if n := activeAdmins(t, s); n != 1 {
			t.Fatalf("ronda %d: deben quedar 1 administrador activo y hay %d", i, n)
		}
	}
}

func TestAsignarRolMientrasSeEliminaNoDejaRolEliminado(t *testing.T) {
	for i := 0; i < rondasCarrera; i++ {
		s := newShop(t)
		roleID := s.newRole(t, "Temporal", models.ViewCatalogs)
		u := unique()
		rs := enParalelo(
			func() resp { return s.app.do(s.Admin, "DELETE", s.path("/roles/"+roleID), nil) },
			func() resp {
				return s.app.do(s.Admin, "POST", s.path("/users"), map[string]any{
					"name": "Usuario " + letters(u), "email": "user" + u + "@ejemplo.com", "password": testPassword, "roleId": roleID})
			},
		)
		var huerfanos int
		err := db.DB.QueryRow(`SELECT COUNT(*) FROM users u JOIN roles r ON r.id = u.role_id
			WHERE u.organization_id = ? AND u.deleted_at IS NULL AND r.deleted_at IS NOT NULL`, s.OrgID).Scan(&huerfanos)
		if err != nil {
			t.Fatal(err)
		}
		if huerfanos != 0 {
			t.Fatalf("ronda %d: quedó un usuario con rol eliminado (%s / %s)", i, rs[0], rs[1])
		}
	}
}

func TestNoAsignarUsuariosAUnRolInactivo(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	adminInactivo := s.newRole(t, "Admin inactivo", models.UpdateUsers, models.UpdateRoles)
	expect(t, "desactivar rol vacío", s.app.do(s.Admin, "PATCH", s.path("/roles/"+adminInactivo+"/status"), map[string]any{"active": false}), http.StatusOK)

	u := unique()
	expect(t, "crear usuario con rol inactivo", s.app.do(s.Admin, "POST", s.path("/users"), map[string]any{
		"name": "Usuario " + letters(u), "email": "user" + u + "@ejemplo.com", "password": testPassword, "roleId": adminInactivo}), http.StatusBadRequest)
	adminID := s.adminUserID(t)
	expect(t, "mover único admin a rol inactivo", s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID+"/users/"+adminID, map[string]any{
		"name": "Administrador", "email": "admin" + u + "@ejemplo.com", "roleId": adminInactivo}), http.StatusBadRequest)
	if n := activeAdmins(t, s); n != 1 {
		t.Fatalf("la organización quedó con %d administradores activos, quiero 1", n)
	}
}

func TestRolInactivoConUsuarioInactivoYReactivacion(t *testing.T) {
	s := newShop(t)
	roleID := s.newRole(t, "Con inactivo", models.ViewCatalogs)
	userID, _, _ := s.newUser(t, roleID)
	expect(t, "desactivar usuario", s.app.do(s.Admin, "PATCH", s.path("/users/"+userID+"/status"), map[string]any{"active": false}), http.StatusNoContent)
	expect(t, "desactivar rol con usuario inactivo", s.app.do(s.Admin, "PATCH", s.path("/roles/"+roleID+"/status"), map[string]any{"active": false}), http.StatusConflict)

	// Un dato anterior a KAN-154 puede tener usuario inactivo y rol inactivo.
	if _, err := db.DB.Exec(`UPDATE roles SET active = 0 WHERE id = ?`, roleID); err != nil {
		t.Fatal(err)
	}
	expect(t, "reactivar usuario bajo rol inactivo", s.app.do(s.Admin, "PATCH", s.path("/users/"+userID+"/status"), map[string]any{"active": true}), http.StatusBadRequest)
}

func TestRenombrarRolConservaSusPermisos(t *testing.T) {
	s := newShop(t)
	roleID := s.newRole(t, "Antes", models.ViewCatalogs, models.UpdateCatalogs)
	expect(t, "renombrar sin permisos", s.app.do(s.Admin, "PUT", s.path("/roles/"+roleID), map[string]any{"name": "Después"}), http.StatusOK)
	r := s.app.do(s.Admin, "GET", s.path("/roles/"+roleID), nil)
	expect(t, "leer rol renombrado", r, http.StatusOK)
	var role models.Role
	r.decode(t, &role)
	if role.Name != "Después" || len(role.Permissions) != 2 || !models.HasPermission(role.Permissions, models.ViewCatalogs) || !models.HasPermission(role.Permissions, models.UpdateCatalogs) {
		t.Fatalf("el renombrado cambió los permisos: %+v", role)
	}
}

func TestDesactivarRolConUsuariosDa409YNoRompeLogin(t *testing.T) {
	s := newShop(t)
	roleID := s.newRole(t, "Cajero2", models.ViewCatalogs)
	_, email, _ := s.newUser(t, roleID)

	r := s.app.do(s.Admin, "PATCH", s.path("/roles/"+roleID+"/status"), map[string]any{"active": false})
	expect(t, "desactivar rol con usuarios", r, http.StatusConflict)
	if !strings.Contains(r.String(), "reasígnalos primero") {
		t.Errorf("el mensaje debe pedir reasignar: %s", r)
	}
	s.app.login(t, email, testPassword) // el rol sigue activo: el login funciona

	// Sin usuarios asignados sí se puede desactivar.
	vacio := s.newRole(t, "Vacio", models.ViewCatalogs)
	expect(t, "desactivar rol sin usuarios",
		s.app.do(s.Admin, "PATCH", s.path("/roles/"+vacio+"/status"), map[string]any{"active": false}), http.StatusOK)
}
