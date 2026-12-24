package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"hook-repair/db"
	"hook-repair/models"
)

// Bitácora: qué se registra, quién lo ve y que ningún cambio quede sin registro.

// audit devuelve las filas más recientes que ve ese usuario.
func (s *shop) audit(t *testing.T, query string) []models.AuditEntry {
	t.Helper()
	return getPage[models.AuditEntry](t, s.app, s.Admin, s.path("/audit?pageSize=200"+query)).Items
}

func findAudit(entries []models.AuditEntry, action, entity, id string) *models.AuditEntry {
	for i, e := range entries {
		if e.Action == action && e.Entity == entity && e.EntityID == id {
			return &entries[i]
		}
	}
	return nil
}

func TestBitacoraRegistraLosCambios(t *testing.T) {
	s := newShop(t)
	a := s.app
	adminID := s.adminUserID(t)
	userID, _, _ := s.newUser(t, s.roles["Cajero"].ID)
	roleID := s.newRole(t, "Mostrador", models.ViewPos)
	productID := s.newProduct(t, map[string]any{"inStock": 5})
	categoryID := s.create(t, "/categories", map[string]any{"name": "Temporal " + unique(), "icon": "box"})
	order := s.newPurchaseOrder(t, models.PurchaseOrderProduct{ProductID: productID, Quantity: 2})

	movementID := s.create(t, "/inventory/movements", map[string]any{"productId": productID, "type": "Exit", "quantity": 1})
	receiptID := s.create(t, "/goods-receipts", map[string]any{"purchaseOrderId": order.ID})
	for _, step := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", "/users/" + userID + "/status", map[string]any{"active": false}},
		{"DELETE", "/users/" + userID, nil},
		{"PUT", "/roles/" + roleID, map[string]any{"name": "Mostrador " + unique(), "permissions": []string{models.ViewPos, models.UpdatePos}}},
		{"DELETE", "/roles/" + roleID, nil},
		{"PATCH", "/categories/" + categoryID + "/status", map[string]any{"active": false}},
		{"DELETE", "/categories/" + categoryID, nil},
	} {
		expect(t, step.method+" "+step.path, a.do(s.Admin, step.method, s.path(step.path), step.body), http.StatusOK)
	}

	entries := s.audit(t, "")
	for _, want := range [][3]string{
		{models.AuditCreate, "organizations", s.OrgID},
		{models.AuditLogin, "users", adminID},
		{models.AuditCreate, "users", userID},
		{models.AuditDeactivate, "users", userID},
		{models.AuditDelete, "users", userID},
		{models.AuditCreate, "roles", roleID},
		{models.AuditUpdate, "roles", roleID},
		{models.AuditDelete, "roles", roleID},
		{models.AuditCreate, "products", productID},
		{models.AuditCreate, "movements", movementID},
		{models.AuditCreate, "purchase-orders", order.ID},
		{models.AuditCreate, "goods-receipts", receiptID},
		{models.AuditDeactivate, "categories", categoryID},
		{models.AuditDelete, "categories", categoryID},
	} {
		e := findAudit(entries, want[0], want[1], want[2])
		if e == nil {
			t.Errorf("falta %v", want)
			continue
		}
		if e.UserName == "" || e.Target == "" {
			t.Errorf("%v sin usuario o sin registro: %+v", want, e)
		}
	}
	if !slices.IsSortedFunc(entries, func(x, y models.AuditEntry) int { return y.CreatedAtUtc.Compare(x.CreatedAtUtc) }) {
		t.Error("lo más reciente debe ir primero")
	}
}

func TestBitacoraGuardaElValorAnteriorSinContrasenas(t *testing.T) {
	s := newShop(t)
	userID, email, _ := s.newUser(t, s.roles["Cajero"].ID)
	expect(t, "editar usuario", s.app.do(s.Admin, "PUT", s.path("/users/"+userID),
		map[string]any{"name": "Nombre Nuevo", "email": email, "password": otraPassword}), http.StatusOK)

	e := findAudit(s.audit(t, "&entity=users"), models.AuditUpdate, "users", userID)
	if e == nil {
		t.Fatal("falta la edición")
	}
	var detail map[string]any
	if err := json.Unmarshal(e.Detail, &detail); err != nil {
		t.Fatal(err)
	}
	name, _ := detail["name"].(map[string]any)
	if name["to"] != "Nombre Nuevo" || name["from"] == nil || name["from"] == "" {
		t.Errorf("cambio de nombre: %v", detail)
	}
	if detail["password"] != true || detail["email"] != nil {
		t.Errorf("solo debe anotar que cambió la contraseña: %v", detail)
	}
	var leaked int
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE detail LIKE ? OR detail LIKE ? OR detail LIKE '%$2a$%'`,
		"%"+otraPassword+"%", "%"+testPassword+"%").Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Errorf("%d filas llevan una contraseña o su hash", leaked)
	}
}

func TestBitacoraSesiones(t *testing.T) {
	s := newShop(t)
	a := s.app
	userID, email, cookie := s.newUser(t, s.roles["Cajero"].ID)
	const ip = "203.0.113.77"
	if rec := a.loginRaw(ip, email, "no-es-la-clave"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("login malo: %d", rec.Code)
	}
	wrong := "tampoco-es-esta"
	expect(t, "contraseña actual mala", a.do(cookie, "PUT", "/api/users/me", perfilBody("Persona", "x"+email, &wrong)), http.StatusBadRequest)
	expect(t, "logout", a.do(cookie, "POST", "/api/auth/logout", nil), http.StatusNoContent)

	entries := s.audit(t, "&entity=users")
	for _, action := range []string{models.AuditLogin, models.AuditLoginFailed, models.AuditWrongPassword, models.AuditLogout} {
		if findAudit(entries, action, "users", userID) == nil {
			t.Errorf("falta %s", action)
		}
	}
	if e := findAudit(entries, models.AuditLoginFailed, "users", userID); e != nil && (e.IP != ip || e.UserName != "") {
		t.Errorf("el intento fallido lleva la IP y ningún usuario: %+v", e)
	}
}

func TestBitacoraCorreoDesconocidoSoloEnPlataforma(t *testing.T) {
	s := newShop(t)
	a := s.app
	const ip = "203.0.113.78"
	typed := "secreto-escrito-en-el-correo" + unique()
	a.loginRaw(ip, typed, "x")
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	page := getPage[models.AuditEntry](t, a, plat, "/api/"+a.platformID+"/audit?q="+ip)
	if page.Total != 1 || page.Items[0].Action != models.AuditLoginFailed || page.Items[0].Target != "" {
		t.Errorf("la plataforma debe ver el intento sin el correo escrito: %+v", page)
	}
	if got := s.audit(t, "&q="+ip); len(got) != 0 {
		t.Errorf("un taller no lo ve: %+v", got)
	}
}

func TestBitacoraAislaOrganizaciones(t *testing.T) {
	s, other := newShop(t), newShop(t)
	otherAdmin := other.adminUserID(t)
	for _, e := range s.audit(t, "") {
		if e.EntityID == otherAdmin && e.Entity == "users" {
			t.Errorf("se ve la bitácora de otro taller: %+v", e)
		}
	}
	expect(t, "bitácora ajena", s.app.do(s.Admin, "GET", other.path("/audit"), nil), http.StatusForbidden)

	// Lo que la plataforma hizo en el taller se ve, sin la IP de su personal.
	created := findAudit(s.audit(t, ""), models.AuditCreate, "organizations", s.OrgID)
	if created == nil || created.UserName == "" || created.IP != "" {
		t.Errorf("alta hecha por la plataforma: %+v", created)
	}
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	page := getPage[models.AuditEntry](t, s.app, plat, "/api/"+s.app.platformID+"/audit?entity=organizations&pageSize=200")
	if e := findAudit(page.Items, models.AuditCreate, "organizations", s.OrgID); e == nil || e.IP == "" {
		t.Errorf("la plataforma debe ver lo que hizo su personal, con IP: %+v", e)
	}
}

func TestBitacoraPermisoYFiltros(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, _, manager := s.newUser(t, s.roles["Gerente"].ID)
	expect(t, "gerente sin permiso", a.do(manager, "GET", s.path("/audit"), nil), http.StatusForbidden)
	expect(t, "sin sesión", a.do(nil, "GET", s.path("/audit"), nil), http.StatusUnauthorized)
	expect(t, "página", a.do(s.Admin, "GET", "/settings/organization/audit", nil), http.StatusOK)
	expect(t, "página sin permiso", a.do(manager, "GET", "/settings/organization/audit", nil), http.StatusFound)
	expect(t, "tipo desconocido", a.do(s.Admin, "GET", s.path("/audit?entity=nada"), nil), http.StatusBadRequest)
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if r := a.do(s.Admin, method, s.path("/audit"), map[string]any{}); r.Code < 400 {
			t.Errorf("%s /audit no debe existir: %s", method, r)
		}
	}
	for _, e := range s.audit(t, "&entity=roles") {
		if e.Entity != "roles" {
			t.Errorf("el filtro dejó pasar %+v", e)
		}
	}
}

// Si la bitácora no se puede escribir, el cambio se revierte.
func TestSinBitacoraNoHayCambio(t *testing.T) {
	withFreshDatabase(t, func() {
		models.SeedRootAdmin()
		var actorID string
		if err := db.DB.QueryRow(`SELECT id FROM users`).Scan(&actorID); err != nil {
			t.Fatal(err)
		}
		actor, err := models.GetSessionUser(actorID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.DB.Exec(`DROP TABLE audit_log`); err != nil {
			t.Fatal(err)
		}
		if _, err := models.CreateRole(actor, actor.OrganizationID, models.SaveRoleRequest{Name: "Nuevo", Permissions: []string{models.ViewPos}}); err == nil {
			t.Error("crear un rol sin bitácora debe fallar")
		}
		if err := models.InvalidateSessions(actor); err == nil {
			t.Error("cerrar sesión sin bitácora debe fallar")
		}
		var saved int
		if err := db.DB.QueryRow(`SELECT COUNT(*) FROM roles WHERE name = 'Nuevo'`).Scan(&saved); err != nil || saved != 0 {
			t.Errorf("el rol quedó guardado: %d %v", saved, err)
		}
	})
}

func TestMovimientosGuardanQuienLosRegistro(t *testing.T) {
	s := newShop(t)
	productID := s.newProduct(t, map[string]any{"inStock": 3})
	order := s.newPurchaseOrder(t, models.PurchaseOrderProduct{ProductID: productID, Quantity: 1})
	s.create(t, "/goods-receipts", map[string]any{"purchaseOrderId": order.ID})
	s.create(t, "/inventory/movements", map[string]any{"productId": productID, "type": "Exit", "quantity": 1})
	page := getPage[models.Movement](t, s.app, s.Admin, s.path("/inventory/movements?productId="+productID))
	if page.Total != 3 {
		t.Fatalf("quiero stock inicial, recepción y salida; hay %d", page.Total)
	}
	for _, m := range page.Items {
		if m.CreatedBy == "" {
			t.Errorf("movimiento sin autor: %+v", m)
		}
	}
}

// Una base anterior recibe la tabla, la columna y el permiso una sola vez, en
// todos los roles que administran usuarios y roles.
func TestMigracionDeBitacora(t *testing.T) {
	withFreshDatabase(t, func() {
		models.SeedRootAdmin()
		models.EnsureDefaultRoles()
		for _, q := range []string{
			`DROP TABLE audit_log`,
			`ALTER TABLE inventory_movements DROP COLUMN created_by`,
			`DELETE FROM app_migrations WHERE name = 'permiso-bitacora'`,
			`UPDATE roles SET permissions = '["Users.Update","Roles.Update"]', name = 'Dueño' WHERE name = 'Administrador'`,
			`UPDATE roles SET permissions = JSON_REMOVE(permissions, JSON_UNQUOTE(JSON_SEARCH(permissions, 'one', 'Audit.View'))) WHERE is_protected = 1`,
		} {
			if _, err := db.DB.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		db.EnsureSchema()
		db.EnsureSchema()
		models.EnsureDefaultRoles()
		for name, want := range map[string]bool{"Dueño": true, "Super Administrador": true, "Gerente": false, "Cajero": false} {
			var has bool
			if err := db.DB.QueryRow(`SELECT JSON_SEARCH(permissions, 'one', 'Audit.View') IS NOT NULL FROM roles WHERE name = ?`, name).Scan(&has); err != nil {
				t.Fatal(err)
			}
			if has != want {
				t.Errorf("%s: Audit.View = %v, quiero %v", name, has, want)
			}
		}
		// Quitarlo después se respeta en el siguiente arranque.
		if _, err := db.DB.Exec(`UPDATE roles SET permissions = '["Users.Update","Roles.Update"]' WHERE name = 'Dueño'`); err != nil {
			t.Fatal(err)
		}
		models.EnsureDefaultRoles()
		var again bool
		if err := db.DB.QueryRow(`SELECT JSON_SEARCH(permissions, 'one', 'Audit.View') IS NOT NULL FROM roles WHERE name = 'Dueño'`).Scan(&again); err != nil || again {
			t.Errorf("no debe volver a darse: %v %v", again, err)
		}
	})
}
