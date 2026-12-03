package main

import (
	"net/http"
	"strings"
	"testing"

	"hook-repair/models"
)

// KAN-169: rutas de error y páginas poco cubiertas (catálogos, páginas,
// inventario y organizaciones).

const missingID = "987654321"

// catalogKind describe un catálogo CRUD de /api/:orgId/<path>.
type catalogKind struct {
	path string
	// body arma un cuerpo válido (con nombre nuevo cada vez).
	body func(t *testing.T, s *shop) map[string]any
}

func catalogKinds() []catalogKind {
	name := func(prefix string) string { return prefix + " " + unique() }
	return []catalogKind{
		{"/categories", func(t *testing.T, s *shop) map[string]any {
			return map[string]any{"name": name("Cat"), "icon": "x"}
		}},
		{"/brands", func(t *testing.T, s *shop) map[string]any { return map[string]any{"name": name("Marca")} }},
		{"/models", func(t *testing.T, s *shop) map[string]any {
			return map[string]any{"name": name("Modelo"), "brandId": s.create(t, "/brands", map[string]any{"name": name("Marca")})}
		}},
		{"/services", func(t *testing.T, s *shop) map[string]any {
			return map[string]any{"name": name("Servicio"), "retailPrice": 1, "publicPrice": 1, "distributorPrice": 1}
		}},
		{"/clients", func(t *testing.T, s *shop) map[string]any {
			return map[string]any{"name": name("Cliente"), "phone1": "6621234567"}
		}},
		{"/suppliers", func(t *testing.T, s *shop) map[string]any {
			return map[string]any{"name": name("Prov"), "phone1": "6621234567", "email": "p" + unique() + "@ejemplo.com"}
		}},
		{"/products", func(t *testing.T, s *shop) map[string]any { return s.productBody(t, nil) }},
	}
}

func TestCatalogos_CicloFelizDeCadaCatalogo(t *testing.T) {
	s := newShop(t)
	for _, k := range catalogKinds() {
		t.Run(k.path, func(t *testing.T) {
			id := s.create(t, k.path, k.body(t, s))
			item := s.path(k.path + "/" + id)
			expect(t, "GET", s.app.do(s.Admin, "GET", item, nil), http.StatusOK)

			update := k.body(t, s)
			expect(t, "PUT", s.app.do(s.Admin, "PUT", item, update), http.StatusOK)

			// Sin cuerpo desactiva; ?active=true y {"isActive": true} reactivan.
			expect(t, "PATCH sin cuerpo", s.app.do(s.Admin, "PATCH", item+"/status", nil), http.StatusOK)
			expect(t, "PATCH ?active=true", s.app.do(s.Admin, "PATCH", item+"/status?active=true", nil), http.StatusOK)
			expect(t, "PATCH isActive", s.app.do(s.Admin, "PATCH", item+"/status", map[string]bool{"isActive": false}), http.StatusOK)
			expect(t, "PATCH active", s.app.do(s.Admin, "PATCH", item+"/status", map[string]bool{"active": true}), http.StatusOK)

			list := s.app.do(s.Admin, "GET", s.path(k.path+"?active=true&page=1&pageSize=5"), nil)
			expect(t, "listado", list, http.StatusOK)
			expect(t, "DELETE", s.app.do(s.Admin, "DELETE", item, nil), http.StatusOK)
			expect(t, "GET tras DELETE", s.app.do(s.Admin, "GET", item, nil), http.StatusNotFound)
		})
	}
}

func TestCatalogos_IdsInvalidosYRegistrosInexistentes(t *testing.T) {
	s := newShop(t)
	for _, k := range catalogKinds() {
		t.Run(k.path, func(t *testing.T) {
			body := k.body(t, s)
			for _, id := range []string{"abc", "0x10", "-1", missingID} {
				item := s.path(k.path + "/" + id)
				expect(t, "GET "+id, s.app.do(s.Admin, "GET", item, nil), http.StatusNotFound)
				expect(t, "PUT "+id, s.app.do(s.Admin, "PUT", item, body), http.StatusNotFound)
				expect(t, "PATCH "+id, s.app.do(s.Admin, "PATCH", item+"/status", nil), http.StatusNotFound)
				expect(t, "DELETE "+id, s.app.do(s.Admin, "DELETE", item, nil), http.StatusNotFound)
			}
		})
	}
	expect(t, "impacto de marca inexistente", s.app.do(s.Admin, "GET", s.path("/brands/abc/delete-impact"), nil), http.StatusNotFound)
}

func TestCatalogos_ValidacionYCuerposMalos(t *testing.T) {
	s := newShop(t)
	for _, k := range catalogKinds() {
		t.Run(k.path, func(t *testing.T) {
			id := s.create(t, k.path, k.body(t, s))
			item := s.path(k.path + "/" + id)
			// Un JSON que no es un objeto no se puede leer.
			expect(t, "POST con cuerpo ilegible", s.app.do(s.Admin, "POST", s.path(k.path), "no es un objeto"), http.StatusBadRequest)
			expect(t, "PUT con cuerpo ilegible", s.app.do(s.Admin, "PUT", item, "no es un objeto"), http.StatusBadRequest)
			expect(t, "PATCH con cuerpo ilegible", s.app.do(s.Admin, "PATCH", item+"/status", "no es un objeto"), http.StatusBadRequest)
			// Sin nombre u otros campos obligatorios.
			expect(t, "POST vacío", s.app.do(s.Admin, "POST", s.path(k.path), map[string]any{}), http.StatusBadRequest)
			expect(t, "PUT vacío", s.app.do(s.Admin, "PUT", item, map[string]any{}), http.StatusBadRequest)
			// Paginación y filtros mal formados.
			expect(t, "page=0", s.app.do(s.Admin, "GET", s.path(k.path+"?page=0"), nil), http.StatusBadRequest)
			expect(t, "pageSize=x", s.app.do(s.Admin, "GET", s.path(k.path+"?pageSize=x"), nil), http.StatusBadRequest)
			expect(t, "active=quizá", s.app.do(s.Admin, "GET", s.path(k.path+"?active=quiza"), nil), http.StatusBadRequest)
		})
	}
}

func TestCatalogos_SinPermisoDa403(t *testing.T) {
	s := newShop(t)
	// El rol solo tiene Punto de venta: no toca ningún catálogo ni el inventario.
	_, _, user := s.newUser(t, s.newRole(t, "Solo POS", models.ViewPos))
	for _, k := range catalogKinds() {
		t.Run(k.path, func(t *testing.T) {
			id := s.create(t, k.path, k.body(t, s))
			item := s.path(k.path + "/" + id)
			body := k.body(t, s)
			expect(t, "GET listado", s.app.do(user, "GET", s.path(k.path), nil), http.StatusForbidden)
			expect(t, "GET uno", s.app.do(user, "GET", item, nil), http.StatusForbidden)
			expect(t, "POST", s.app.do(user, "POST", s.path(k.path), body), http.StatusForbidden)
			expect(t, "PUT", s.app.do(user, "PUT", item, body), http.StatusForbidden)
			expect(t, "PATCH", s.app.do(user, "PATCH", item+"/status", nil), http.StatusForbidden)
			expect(t, "DELETE", s.app.do(user, "DELETE", item, nil), http.StatusForbidden)
			// El registro sigue intacto.
			expect(t, "sigue existiendo", s.app.do(s.Admin, "GET", item, nil), http.StatusOK)
		})
	}
	expect(t, "impacto de marca", s.app.do(user, "GET", s.path("/brands/1/delete-impact"), nil), http.StatusForbidden)
}

func TestCatalogos_NombreRepetidoDa409(t *testing.T) {
	s := newShop(t)
	for _, path := range []string{"/categories", "/brands"} {
		t.Run(path, func(t *testing.T) {
			name := "Repetido " + unique()
			s.create(t, path, map[string]any{"name": name})
			expect(t, "alta repetida", s.app.do(s.Admin, "POST", s.path(path), map[string]any{"name": name}), http.StatusConflict)
			other := s.create(t, path, map[string]any{"name": "Otro " + unique()})
			expect(t, "renombrar a uno existente", s.app.do(s.Admin, "PUT", s.path(path+"/"+other), map[string]any{"name": name}), http.StatusConflict)
		})
	}
	// Un modelo no puede apuntar a una marca que no existe.
	r := s.app.do(s.Admin, "POST", s.path("/models"), map[string]any{"name": "Modelo " + unique(), "brandId": missingID})
	if r.Code != http.StatusBadRequest && r.Code != http.StatusNotFound && r.Code != http.StatusConflict {
		t.Errorf("modelo con marca inexistente: %s", r)
	}
}

// ── Páginas ────────────────────────────────────────────────────────────

var settingsAndInventoryPages = []string{
	"/dashboard",
	"/point-of-sale", "/repairs", "/reports",
	"/inventory/products", "/inventory/movements", "/inventory/purchase-orders",
	"/inventory/grn", "/inventory/rma", "/inventory/special-orders", "/inventory/bundles", "/inventory/stock-count",
	"/settings/profile", "/settings/organization", "/settings/organization/users", "/settings/organization/roles",
	"/settings/crm/clients", "/settings/crm/suppliers",
	"/settings/inventory/categories", "/settings/inventory/brands", "/settings/inventory/models",
	"/settings/repairs/services", "/settings/repairs/statuses", "/settings/registers",
}

func TestPaginas_RenderizanConSesion(t *testing.T) {
	s := newShop(t)
	for _, page := range settingsAndInventoryPages {
		r := s.app.do(s.Admin, "GET", page, nil)
		expect(t, page, r, http.StatusOK)
		if !strings.Contains(r.Hdr.Get("Content-Type"), "text/html") {
			t.Errorf("%s: Content-Type = %q", page, r.Hdr.Get("Content-Type"))
		}
		if !strings.Contains(string(r.Body), "</html>") {
			t.Errorf("%s: la página no terminó de renderizar", page)
		}
	}
	// El menú de Inventario y el de Configuración marcan la opción activa.
	inv := string(s.app.do(s.Admin, "GET", "/inventory/grn", nil).Body)
	if !strings.Contains(inv, "/inventory/products") || !strings.Contains(inv, "En construcción") && !strings.Contains(inv, "en construcción") {
		t.Errorf("la página de GRN no muestra el menú de inventario ni el aviso de construcción")
	}
}

func TestPaginas_SinSesionVanAlLogin(t *testing.T) {
	a := app(t)
	for _, page := range append([]string{"/organizations", "/inventory", "/settings"}, settingsAndInventoryPages...) {
		r := a.do(nil, "GET", page, nil)
		expect(t, page, r, http.StatusFound)
		if loc := r.Hdr.Get("Location"); loc != "/login" {
			t.Errorf("%s sin sesión: Location = %q, quiero /login", page, loc)
		}
	}
	expect(t, "login sin sesión", a.do(nil, "GET", "/login", nil), http.StatusOK)
	home := a.do(nil, "GET", "/", nil)
	expect(t, "inicio sin sesión", home, http.StatusFound)
	if loc := home.Hdr.Get("Location"); loc != "/login" {
		t.Errorf("inicio sin sesión: %q", loc)
	}
}

func TestPaginas_RedireccionesConSesion(t *testing.T) {
	s := newShop(t)
	for path, want := range map[string]string{
		"/":          "/dashboard",
		"/login":     "/dashboard",
		"/inventory": "/inventory/products",
		"/settings":  "/settings/organization",
		"/no-existe": "/",
	} {
		r := s.app.do(s.Admin, "GET", path, nil)
		expect(t, path, r, http.StatusFound)
		if loc := r.Hdr.Get("Location"); loc != want {
			t.Errorf("%s: Location = %q, quiero %q", path, loc, want)
		}
	}
}

func TestPaginas_SinPermisoVuelvenAlDashboard(t *testing.T) {
	s := newShop(t)
	_, _, user := s.newUser(t, s.newRole(t, "Sin accesos", models.ViewPos))
	denied := []string{
		"/organizations", // además exige ser de la plataforma
		"/repairs", "/reports",
		"/inventory/products", "/inventory/movements", "/inventory/purchase-orders",
		"/settings/organization/users", "/settings/organization/roles",
		"/settings/crm/clients", "/settings/crm/suppliers",
		"/settings/inventory/categories", "/settings/inventory/brands", "/settings/inventory/models",
		"/settings/repairs/services", "/settings/repairs/statuses",
	}
	for _, page := range denied {
		r := s.app.do(user, "GET", page, nil)
		expect(t, page, r, http.StatusFound)
		want := "/dashboard?denied=1"
		if page == "/organizations" {
			want = "/dashboard" // RequirePagePlatform no agrega el aviso
		}
		if loc := r.Hdr.Get("Location"); loc != want {
			t.Errorf("%s: Location = %q, quiero %q", page, loc, want)
		}
	}
	// Las páginas sin permiso propio sí se ven.
	for _, page := range []string{"/dashboard", "/point-of-sale", "/settings/profile", "/settings/organization", "/settings/registers"} {
		expect(t, page, s.app.do(user, "GET", page, nil), http.StatusOK)
	}
	// Administrador de un taller (no plataforma) tampoco entra a /organizations.
	r := s.app.do(s.Admin, "GET", "/organizations", nil)
	expect(t, "/organizations de un taller", r, http.StatusFound)
}

func TestPaginas_PlataformaVeOrganizaciones(t *testing.T) {
	a := app(t)
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	r := a.do(plat, "GET", "/organizations", nil)
	expect(t, "/organizations", r, http.StatusOK)
	if !strings.Contains(string(r.Body), "Organizaciones") {
		t.Error("la página de organizaciones no muestra su título")
	}
}

// ── Inventario ─────────────────────────────────────────────────────────

func TestInventario_RutasDeError(t *testing.T) {
	s := newShop(t)
	get := func(what, path string, want int) {
		t.Helper()
		expect(t, what, s.app.do(s.Admin, "GET", s.path(path), nil), want)
	}
	// Productos: filtros inválidos y estadísticas.
	get("estadísticas", "/products/stats", http.StatusOK)
	get("opciones", "/products/options", http.StatusOK)
	get("filtro de categoría inválido", "/products?categoryId=abc", http.StatusBadRequest)
	get("filtro de marca inválido", "/products?brandId=abc", http.StatusBadRequest)
	get("filtro de proveedor inválido", "/products?supplierId=abc", http.StatusBadRequest)
	get("filtros válidos", "/products?name=a&model=b&status=InStock&categoryId=1&brandId=1&supplierId=1", http.StatusOK)

	// Movimientos.
	get("movimientos", "/inventory/movements", http.StatusOK)
	get("movimientos de un producto", "/inventory/movements?productId=1", http.StatusOK)
	get("productId inválido", "/inventory/movements?productId=abc", http.StatusBadRequest)
	get("movimiento con id inválido", "/inventory/movements/abc", http.StatusNotFound)
	get("movimiento inexistente", "/inventory/movements/"+missingID, http.StatusNotFound)
	post := func(what, path string, body any, want int) {
		t.Helper()
		expect(t, what, s.app.do(s.Admin, "POST", s.path(path), body), want)
	}
	post("movimiento ilegible", "/inventory/movements", "x", http.StatusBadRequest)
	post("movimiento vacío", "/inventory/movements", map[string]any{}, http.StatusBadRequest)
	post("movimiento de producto inexistente", "/inventory/movements",
		map[string]any{"productId": missingID, "type": "Entry", "quantity": 1}, http.StatusNotFound)

	// Órdenes de compra.
	get("órdenes", "/purchase-orders", http.StatusOK)
	get("orden con id inválido", "/purchase-orders/abc", http.StatusNotFound)
	get("orden inexistente", "/purchase-orders/"+missingID, http.StatusNotFound)
	post("orden ilegible", "/purchase-orders", "x", http.StatusBadRequest)
	post("orden vacía", "/purchase-orders", map[string]any{}, http.StatusBadRequest)
	expect(t, "estado de orden inexistente", s.app.do(s.Admin, "PATCH", s.path("/purchase-orders/"+missingID), map[string]any{"status": "Waiting"}), http.StatusNotFound)
	expect(t, "estado de orden con id inválido", s.app.do(s.Admin, "PATCH", s.path("/purchase-orders/abc"), map[string]any{"status": "Waiting"}), http.StatusNotFound)

	// Recepciones.
	get("recepciones", "/goods-receipts", http.StatusOK)
	get("recepciones de una orden", "/goods-receipts?purchaseOrderId=1", http.StatusOK)
	get("purchaseOrderId inválido", "/goods-receipts?purchaseOrderId=abc", http.StatusBadRequest)
	get("recepción con id inválido", "/goods-receipts/abc", http.StatusNotFound)
	get("recepción inexistente", "/goods-receipts/"+missingID, http.StatusNotFound)
	post("recepción ilegible", "/goods-receipts", "x", http.StatusBadRequest)
	post("recepción vacía", "/goods-receipts", map[string]any{}, http.StatusBadRequest)
	post("recepción de orden inexistente", "/goods-receipts",
		map[string]any{"purchaseOrderId": missingID, "lines": []any{map[string]any{"purchaseOrderLineId": "1", "receivedQuantity": 1}}}, http.StatusNotFound)
}

func TestInventario_SinPermisoDa403(t *testing.T) {
	s := newShop(t)
	_, _, user := s.newUser(t, s.newRole(t, "Solo POS", models.ViewPos))
	for _, path := range []string{"/products/stats", "/products/options", "/inventory/movements", "/inventory/movements/1",
		"/purchase-orders", "/purchase-orders/1", "/goods-receipts", "/goods-receipts/1", "/dashboard/summary"} {
		expect(t, "GET "+path, s.app.do(user, "GET", s.path(path), nil), http.StatusForbidden)
	}
	for _, path := range []string{"/inventory/movements", "/purchase-orders", "/goods-receipts"} {
		expect(t, "POST "+path, s.app.do(user, "POST", s.path(path), map[string]any{}), http.StatusForbidden)
	}
	expect(t, "PATCH orden", s.app.do(user, "PATCH", s.path("/purchase-orders/1"), map[string]any{"status": "Waiting"}), http.StatusForbidden)
}

func TestInventario_ResumenDelDashboardSegunPermisos(t *testing.T) {
	s := newShop(t)
	type summary struct {
		ActiveClientsCount *int `json:"activeClientsCount"`
	}
	read := func(cookie *http.Cookie) summary {
		t.Helper()
		r := s.app.do(cookie, "GET", s.path("/dashboard/summary"), nil)
		expect(t, "resumen", r, http.StatusOK)
		var out summary
		r.decode(t, &out)
		return out
	}
	if read(s.Admin).ActiveClientsCount == nil {
		t.Error("el administrador debía ver el conteo de clientes activos")
	}
	_, _, onlyInv := s.newUser(t, s.newRole(t, "Solo inventario", models.ViewInventory))
	if read(onlyInv).ActiveClientsCount != nil {
		t.Error("sin Customers.View no debe venir el conteo de clientes")
	}
	_, _, both := s.newUser(t, s.newRole(t, "Inventario y clientes", models.ViewInventory, models.ViewCustomers))
	if read(both).ActiveClientsCount == nil {
		t.Error("con Customers.View debe venir el conteo de clientes")
	}
}

// ── Organizaciones ─────────────────────────────────────────────────────

func TestOrganizaciones_RutasDeError(t *testing.T) {
	a := app(t)
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	s := newShop(t)
	org := "/api/organizations/" + s.OrgID

	for _, path := range []string{"/api/organizations/abc", "/api/organizations/abc/users", "/api/organizations/abc/roles"} {
		expect(t, "GET "+path, a.do(plat, "GET", path, nil), http.StatusNotFound)
	}
	for _, path := range []string{"/api/organizations/" + missingID, "/api/organizations/" + missingID + "/users", "/api/organizations/" + missingID + "/roles"} {
		expect(t, "GET "+path, a.do(plat, "GET", path, nil), http.StatusNotFound)
	}
	expect(t, "PUT con id inválido", a.do(plat, "PUT", "/api/organizations/abc", map[string]any{"name": "X"}), http.StatusNotFound)
	expect(t, "PUT de una inexistente", a.do(plat, "PUT", "/api/organizations/"+missingID, map[string]any{"name": "X " + unique(), "email": "x" + unique() + "@ejemplo.com"}), http.StatusNotFound)
	expect(t, "PUT ilegible", a.do(plat, "PUT", org, "x"), http.StatusBadRequest)
	expect(t, "PUT vacío", a.do(plat, "PUT", org, map[string]any{}), http.StatusBadRequest)
	expect(t, "POST ilegible", a.do(plat, "POST", "/api/organizations", "x"), http.StatusBadRequest)
	expect(t, "POST vacío", a.do(plat, "POST", "/api/organizations", map[string]any{}), http.StatusBadRequest)
	expect(t, "PATCH con id inválido", a.do(plat, "PATCH", "/api/organizations/abc/status", nil), http.StatusNotFound)
	expect(t, "PATCH de una inexistente", a.do(plat, "PATCH", "/api/organizations/"+missingID+"/status", nil), http.StatusNotFound)
	expect(t, "PATCH ilegible", a.do(plat, "PATCH", org+"/status", "x"), http.StatusBadRequest)

	// Usuarios de una organización.
	expect(t, "POST usuario en org inválida", a.do(plat, "POST", "/api/organizations/abc/users", map[string]any{}), http.StatusNotFound)
	expect(t, "POST usuario en org inexistente", a.do(plat, "POST", "/api/organizations/"+missingID+"/users", map[string]any{}), http.StatusNotFound)
	expect(t, "POST usuario ilegible", a.do(plat, "POST", org+"/users", "x"), http.StatusBadRequest)
	expect(t, "POST usuario vacío", a.do(plat, "POST", org+"/users", map[string]any{}), http.StatusBadRequest)
	expect(t, "PUT usuario con org inválida", a.do(plat, "PUT", "/api/organizations/abc/users/1", map[string]any{}), http.StatusNotFound)
	expect(t, "PUT usuario con id inválido", a.do(plat, "PUT", org+"/users/abc", map[string]any{}), http.StatusNotFound)
	expect(t, "PUT usuario ilegible", a.do(plat, "PUT", org+"/users/1", "x"), http.StatusBadRequest)
	expect(t, "PUT usuario inexistente", a.do(plat, "PUT", org+"/users/"+missingID, map[string]any{"name": "Nombre", "email": "n" + unique() + "@ejemplo.com"}), http.StatusNotFound)
	expect(t, "PATCH usuario con org inválida", a.do(plat, "PATCH", "/api/organizations/abc/users/1/status", nil), http.StatusNotFound)
	expect(t, "PATCH usuario con id inválido", a.do(plat, "PATCH", org+"/users/abc/status", nil), http.StatusNotFound)
	expect(t, "PATCH usuario ilegible", a.do(plat, "PATCH", org+"/users/"+missingID+"/status", "x"), http.StatusBadRequest)
	expect(t, "PATCH usuario inexistente", a.do(plat, "PATCH", org+"/users/"+missingID+"/status", nil), http.StatusNotFound)
	expect(t, "DELETE usuario con id inválido", a.do(plat, "DELETE", org+"/users/abc", nil), http.StatusNotFound)
}

func TestOrganizaciones_UsuarioPropioYPermisos(t *testing.T) {
	a := app(t)
	plat := a.login(t, seedAdminEmail, seedAdminPassword)
	s := newShop(t)
	org := "/api/organizations/" + s.OrgID
	adminID := s.adminUserID(t)

	// El único administrador activo no se puede desactivar.
	expect(t, "desactivar al único administrador", a.do(plat, "PATCH", org+"/users/"+adminID+"/status", nil), http.StatusConflict)
	// Con otro administrador, la plataforma desactiva y reactiva por su ruta.
	secondID, _, _ := s.newUser(t, s.roles["Administrador"].ID)
	expect(t, "desactivar usuario", a.do(plat, "PATCH", org+"/users/"+secondID+"/status", nil), http.StatusNoContent)
	expect(t, "reactivar usuario", a.do(plat, "PATCH", org+"/users/"+secondID+"/status", map[string]bool{"active": true}), http.StatusNoContent)

	// Nadie se desactiva a sí mismo: ni por PATCH ni por PUT (el usuario raíz de plataforma).
	var me struct{ User models.SessionUser }
	r := a.do(plat, "GET", "/api/auth/me", nil)
	expect(t, "me", r, http.StatusOK)
	r.decode(t, &me)
	if me.User.ID == "" {
		t.Fatal("/api/auth/me no devolvió el usuario")
	}
	platOrg := "/api/organizations/" + me.User.OrganizationID + "/users/" + me.User.ID
	expect(t, "auto-desactivar por PATCH", a.do(plat, "PATCH", platOrg+"/status", nil), http.StatusBadRequest)
	expect(t, "auto-desactivar por PUT", a.do(plat, "PUT", platOrg, map[string]any{"active": false}), http.StatusBadRequest)

	// El administrador de un taller no usa la API de plataforma ni edita la de otro.
	for _, path := range []string{"/api/organizations", org, org + "/users", org + "/roles"} {
		expect(t, "GET "+path+" como taller", a.do(s.Admin, "GET", path, nil), http.StatusForbidden)
	}
	expect(t, "PATCH usuario como taller", a.do(s.Admin, "PATCH", org+"/users/"+adminID+"/status", nil), http.StatusForbidden)

	// /organizations/mine: lo lee cualquier usuario con sesión; solo el administrador lo edita.
	_, _, plain := s.newUser(t, s.newRole(t, "Solo POS", models.ViewPos))
	expect(t, "GET mine", a.do(plain, "GET", "/api/organizations/mine", nil), http.StatusOK)
	expect(t, "PUT mine sin ser administrador", a.do(plain, "PUT", "/api/organizations/mine", map[string]any{"name": "Nuevo " + unique()}), http.StatusForbidden)
	expect(t, "PUT mine ilegible", a.do(s.Admin, "PUT", "/api/organizations/mine", "x"), http.StatusBadRequest)
	expect(t, "PUT mine vacío", a.do(s.Admin, "PUT", "/api/organizations/mine", map[string]any{}), http.StatusBadRequest)
}
