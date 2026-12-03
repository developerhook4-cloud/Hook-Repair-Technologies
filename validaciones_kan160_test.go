package main

import (
	"net/http"
	"strings"
	"testing"

	"hook-repair/models"
)

// ── KAN-160 / KAN-117: validaciones de nombres, servicios, productos, series,
// organizaciones y teléfonos. KAN-119: crear organización con todos sus datos.

func TestEmpleadoNombreConHTMLDa400(t *testing.T) {
	s := newShop(t)
	u := unique()
	for _, name := range []string{"<b>Ana</b>", "Ana <script>alert(1)</script>", "Ana 123", "Ana@"} {
		r := s.app.do(s.Admin, "POST", s.path("/users"), map[string]any{
			"name": name, "email": "emp" + unique() + "@ejemplo.com", "password": testPassword, "roleId": s.roles["Administrador"].ID})
		expect(t, "empleado con nombre "+name, r, http.StatusBadRequest)
	}
	expect(t, "empleado con nombre válido", s.app.do(s.Admin, "POST", s.path("/users"), map[string]any{
		"name": "María Güemes O'Neil-Ruiz Jr.", "email": "ok" + u + "@ejemplo.com", "password": testPassword, "roleId": s.roles["Administrador"].ID}), http.StatusCreated)
}

func serviceBody(extra map[string]any) map[string]any {
	b := map[string]any{"name": "Servicio " + unique(), "retailPrice": 100, "publicPrice": 120, "distributorPrice": 90}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func TestServicioPrecio3DecimalesDa400(t *testing.T) {
	s := newShop(t)
	for _, field := range []string{"retailPrice", "publicPrice", "distributorPrice"} {
		r := s.app.do(s.Admin, "POST", s.path("/services"), serviceBody(map[string]any{field: 10.123}))
		expect(t, field+" con 3 decimales", r, http.StatusBadRequest)
		if !strings.Contains(r.String(), "999,999,999.99") {
			t.Errorf("el mensaje debería dar el tope: %s", r)
		}
	}
	expect(t, "precio sobre el tope", s.app.do(s.Admin, "POST", s.path("/services"),
		serviceBody(map[string]any{"retailPrice": 1000000000})), http.StatusBadRequest)
	expect(t, "precio con 2 decimales y tope exacto", s.app.do(s.Admin, "POST", s.path("/services"),
		serviceBody(map[string]any{"retailPrice": 999999999.99, "publicPrice": 0.05})), http.StatusCreated)
}

func TestServicioCategoriaInactivaDa400(t *testing.T) {
	s := newShop(t)
	cat := s.create(t, "/categories", map[string]any{"name": "Cat " + unique()})
	expect(t, "servicio con categoría activa", s.app.do(s.Admin, "POST", s.path("/services"),
		serviceBody(map[string]any{"categoryId": cat})), http.StatusCreated)
	expect(t, "desactivar categoría", s.app.do(s.Admin, http.MethodPatch, s.path("/categories/"+cat+"/status"),
		map[string]bool{"active": false}), http.StatusOK)
	r := s.app.do(s.Admin, "POST", s.path("/services"), serviceBody(map[string]any{"categoryId": cat}))
	expect(t, "servicio con categoría inactiva", r, http.StatusBadRequest)
	if !strings.Contains(r.String(), "inactiva") {
		t.Errorf("el mensaje debería decir inactiva: %s", r)
	}
}

func TestServicioNombreDuplicadoDa409(t *testing.T) {
	s := newShop(t)
	name := "Cambio de pantalla " + unique()
	id := s.create(t, "/services", serviceBody(map[string]any{"name": name}))
	expect(t, "mismo nombre", s.app.do(s.Admin, "POST", s.path("/services"), serviceBody(map[string]any{"name": name})), http.StatusConflict)
	expect(t, "mismo nombre en mayúsculas", s.app.do(s.Admin, "POST", s.path("/services"),
		serviceBody(map[string]any{"name": strings.ToUpper(name)})), http.StatusConflict)
	other := s.create(t, "/services", serviceBody(nil))
	expect(t, "editar con nombre ajeno", s.app.do(s.Admin, "PUT", s.path("/services/"+other), serviceBody(map[string]any{"name": name})), http.StatusConflict)
	expect(t, "editar conservando su nombre", s.app.do(s.Admin, "PUT", s.path("/services/"+id), serviceBody(map[string]any{"name": name})), http.StatusOK)
	// Otra organización puede repetir el nombre.
	otherShop := newShop(t)
	expect(t, "mismo nombre en otra organización", otherShop.app.do(otherShop.Admin, "POST", otherShop.path("/services"),
		serviceBody(map[string]any{"name": name})), http.StatusCreated)
}

func TestProductoStockMayorAlTopeDa400(t *testing.T) {
	s := newShop(t)
	r := s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{"inStock": 1_000_001}))
	expect(t, "stock sobre el tope", r, http.StatusBadRequest)
	if !strings.Contains(r.String(), "1,000,000") {
		t.Errorf("el mensaje debería dar el tope: %s", r)
	}
	expect(t, "stock negativo", s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{"inStock": -1})), http.StatusBadRequest)
	expect(t, "stock en el tope", s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{"inStock": 1_000_000})), http.StatusCreated)
	pid := s.newProduct(t, nil)
	expect(t, "movimiento sobre el tope", s.app.do(s.Admin, "POST", s.path("/inventory/movements"),
		map[string]any{"productId": pid, "type": "Entry", "quantity": 1_000_001}), http.StatusBadRequest)
}

func TestProductoSinMarcaDa400(t *testing.T) {
	s := newShop(t)
	body := s.productBody(t, nil)
	delete(body, "brandId")
	r := s.app.do(s.Admin, "POST", s.path("/products"), body)
	expect(t, "producto sin marca", r, http.StatusBadRequest)
	if !strings.Contains(r.String(), "La marca es obligatoria.") {
		t.Errorf("mensaje de marca: %s", r)
	}
	body["brandId"] = nil
	expect(t, "producto con marca null", s.app.do(s.Admin, "POST", s.path("/products"), body), http.StatusBadRequest)
	pid := s.newProduct(t, nil)
	body = s.productBody(t, nil)
	delete(body, "brandId")
	expect(t, "editar producto sin marca", s.app.do(s.Admin, "PUT", s.path("/products/"+pid), body), http.StatusBadRequest)
}

func TestProductoCantidadDecimalDa400(t *testing.T) {
	s := newShop(t)
	expect(t, "stock decimal", s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{"inStock": 1.5})), http.StatusBadRequest)
	pid := s.newProduct(t, nil)
	expect(t, "movimiento con cantidad decimal", s.app.do(s.Admin, "POST", s.path("/inventory/movements"),
		map[string]any{"productId": pid, "type": "Entry", "quantity": 2.5}), http.StatusBadRequest)
}

func TestSerieConEspaciosDa400(t *testing.T) {
	s := newShop(t)
	for _, serial := range []string{"AB 123", "AB-123", "AB#123", " ", strings.Repeat("A", 101)} {
		r := s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{
			"isSerialized": true, "inStock": 1, "serialNumbers": []string{serial}}))
		expect(t, "serie "+serial, r, http.StatusBadRequest)
	}
	expect(t, "serie alfanumérica", s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{
		"isSerialized": true, "inStock": 1, "serialNumbers": []string{"SN" + unique()}})), http.StatusCreated)
	// Los movimientos usan el mismo validador.
	pid := s.newProduct(t, map[string]any{"isSerialized": true})
	expect(t, "entrada con serie con espacios", s.app.do(s.Admin, "POST", s.path("/inventory/movements"),
		map[string]any{"productId": pid, "type": "Entry", "quantity": 1, "serials": []string{"AB 12"}}), http.StatusBadRequest)
}

func TestIMEINumericoDe14Da400(t *testing.T) {
	s := newShop(t)
	for _, imei := range []string{"12345678901234", "1234567890123456"} {
		expect(t, "IMEI numérico de "+imei, s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{
			"isSerialized": true, "inStock": 1, "serialNumbers": []string{imei}})), http.StatusBadRequest)
	}
	// 15 dígitos pasa (sin Luhn).
	expect(t, "IMEI de 15 dígitos", s.app.do(s.Admin, "POST", s.path("/products"), s.productBody(t, map[string]any{
		"isSerialized": true, "inStock": 1, "serialNumbers": []string{"35" + padDigits(unique(), 13)}})), http.StatusCreated)
}

// padDigits rellena con ceros a la izquierda hasta n dígitos.
func padDigits(s string, n int) string {
	for len(s) < n {
		s = "0" + s
	}
	return s[len(s)-n:]
}

func TestOrganizacionWebsiteInvalidoDa400(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	for _, site := range []string{"javascript:alert(1)", "ftp://ejemplo.com", "ejemplo.com", "http://", "https:///ruta", "no es url"} {
		u := unique()
		expect(t, "alta con website "+site, s.app.do(plat, "POST", "/api/organizations",
			map[string]any{"name": "Org " + u, "email": "o" + u + "@ejemplo.com", "website": site}), http.StatusBadRequest)
		expect(t, "edición con website "+site, s.app.do(s.Admin, "PUT", "/api/organizations/mine",
			map[string]any{"name": "Taller " + u, "email": "t" + u + "@ejemplo.com", "website": site}), http.StatusBadRequest)
	}
	u := unique()
	expect(t, "website https válido", s.app.do(plat, "POST", "/api/organizations",
		map[string]any{"name": "Org " + u, "email": "o" + u + "@ejemplo.com", "website": "https://www.ejemplo.com/ruta"}), http.StatusCreated)
}

func TestOrganizacionNombreOEmailDuplicadoDa409(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	var mine models.Organization
	s.app.do(plat, "GET", "/api/organizations/"+s.OrgID, nil).decode(t, &mine)
	u := unique()
	expect(t, "mismo nombre", s.app.do(plat, "POST", "/api/organizations",
		map[string]any{"name": strings.ToUpper(mine.Name), "email": "n" + u + "@ejemplo.com"}), http.StatusConflict)
	expect(t, "mismo email", s.app.do(plat, "POST", "/api/organizations",
		map[string]any{"name": "Org " + u, "email": mine.Email}), http.StatusConflict)
	// Editar otra organización con datos ajenos choca; con los propios no.
	otherID := newShop(t).OrgID
	expect(t, "editar con nombre ajeno", s.app.do(plat, "PUT", "/api/organizations/"+otherID,
		map[string]any{"name": mine.Name, "email": "x" + u + "@ejemplo.com"}), http.StatusConflict)
	expect(t, "editar con email ajeno", s.app.do(plat, "PUT", "/api/organizations/"+otherID,
		map[string]any{"name": "Otra " + u, "email": mine.Email}), http.StatusConflict)
	expect(t, "editar conservando sus datos", s.app.do(plat, "PUT", "/api/organizations/"+s.OrgID,
		map[string]any{"name": mine.Name, "email": mine.Email}), http.StatusOK)
}

func TestTelefono9y11DigitosDa400(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	for _, phone := range []string{"662123456", "66212345678", "+1 662 123 4567", "5266212345678"} {
		u := unique()
		r := s.app.do(plat, "POST", "/api/organizations", map[string]any{"name": "Org " + u, "email": "o" + u + "@ejemplo.com", "phone1": phone})
		expect(t, "organización con teléfono "+phone, r, http.StatusBadRequest)
		if !strings.Contains(r.String(), "exactamente 10 dígitos") {
			t.Errorf("mensaje de teléfono: %s", r)
		}
		expect(t, "info con teléfono "+phone, s.app.do(s.Admin, "PUT", "/api/organizations/mine",
			map[string]any{"name": "Taller " + u, "email": "t" + u + "@ejemplo.com", "phone1": phone}), http.StatusBadRequest)
		expect(t, "cliente con teléfono "+phone, s.app.do(s.Admin, "POST", s.path("/clients"),
			map[string]any{"name": "Cli " + u, "phone1": phone}), http.StatusBadRequest)
		expect(t, "proveedor con teléfono "+phone, s.app.do(s.Admin, "POST", s.path("/suppliers"),
			map[string]any{"name": "Prov " + u, "email": "p" + u + "@ejemplo.com", "phone1": phone}), http.StatusBadRequest)
		expect(t, "cliente con lista de teléfonos "+phone, s.app.do(s.Admin, "POST", s.path("/clients"),
			map[string]any{"name": "Cli " + u, "phones": []phoneBody{ph("celular", phone, true)}}), http.StatusBadRequest)
	}
}

func TestTelefonoMas52SeNormalizaA10(t *testing.T) {
	s := newShop(t)
	for _, phone := range []string{"+52 662 123 4567", "+526621234567", "52 (662) 123-4567", "6621234567"} {
		cid := s.create(t, "/clients", map[string]any{"name": "Cli " + unique(), "phone1": phone})
		var c models.Client
		s.app.do(s.Admin, "GET", s.path("/clients/"+cid), nil).decode(t, &c)
		if c.Phone1 != "6621234567" {
			t.Errorf("%q se guardó como %q", phone, c.Phone1)
		}
	}
}

func TestCrearOrganizacionConDatosCompletos(t *testing.T) {
	s := newShop(t)
	plat := s.app.login(t, seedAdminEmail, seedAdminPassword)
	u := unique()
	r := s.app.do(plat, "POST", "/api/organizations", map[string]any{
		"name": "Org " + u, "email": "o" + u + "@ejemplo.com", "website": "https://www.ejemplo.com",
		"phones":  []phoneBody{ph("fijo", "662 111 2222", true), ph("celular", "+52 662 333 4444", false)},
		"address": map[string]any{"address": "Calle 1 #2", "neighborhood": "Centro", "city": "Hermosillo", "state": "Sonora", "postCode": "83000", "country": "México"},
	})
	expect(t, "crear organización completa", r, http.StatusCreated)
	var created models.Organization
	r.decode(t, &created)
	r = s.app.do(plat, "GET", "/api/organizations/"+created.ID, nil)
	expect(t, "leer organización", r, http.StatusOK)
	var got models.Organization
	r.decode(t, &got)
	if got.Website != "https://www.ejemplo.com" || got.Address.Address != "Calle 1 #2" || got.Address.City != "Hermosillo" ||
		got.Address.State != "Sonora" || got.Address.PostCode != "83000" || got.Address.Neighborhood != "Centro" {
		t.Errorf("datos guardados: %+v", got)
	}
	if len(got.Phones) != 2 || got.Phones[0].Number != "6621112222" || !got.Phones[0].IsPrimary || got.Phones[1].Number != "6623334444" {
		t.Errorf("teléfonos guardados: %+v", got.Phones)
	}
}
