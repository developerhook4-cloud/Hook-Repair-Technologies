package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"hook-repair/db"
	"hook-repair/models"
)

func getPage[T any](t *testing.T, a *testApp, cookie *http.Cookie, path string) models.Page[T] {
	t.Helper()
	r := a.do(cookie, http.MethodGet, path, nil)
	expect(t, path, r, http.StatusOK)
	var page models.Page[T]
	r.decode(t, &page)
	if page.Items == nil {
		t.Fatalf("%s debe devolver items como arreglo: %s", path, r.Body)
	}
	return page
}

func execPaginationFixture(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := db.DB.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func seedPaginationProducts(t *testing.T, orgID string, count int) {
	t.Helper()
	execPaginationFixture(t, `INSERT INTO products
		(organization_id, name, upc, in_stock, stock_warning, cost_price, is_serialized, active)
		WITH RECURSIVE digits(n) AS (SELECT 0 UNION ALL SELECT n + 1 FROM digits WHERE n < 9)
		SELECT ?, CONCAT('Pantalla ', LPAD(seq.n, 5, '0')), CONCAT(?, '-', LPAD(seq.n, 5, '0')),
			6, 2, 250, MOD(seq.n, 5) = 0, 1
		FROM (SELECT a.n + 10*b.n + 100*c.n + 1000*d.n + 10000*e.n AS n
			FROM digits a CROSS JOIN digits b CROSS JOIN digits c CROSS JOIN digits d CROSS JOIN digits e) AS seq
		WHERE seq.n < ?`, orgID, orgID, count)
}

func TestPaginationProducts(t *testing.T) {
	s := newShop(t)
	seedPaginationProducts(t, s.OrgID, 205)
	execPaginationFixture(t, `INSERT INTO products (organization_id, name, active, deleted_at) VALUES
		(?, 'Pantalla %_ única', 0, NULL), (?, 'Pantalla borrada', 1, NOW()), (?, 'Pantalla de otro taller', 1, NULL)`,
		s.OrgID, s.OrgID, s.app.platformID)
	path := s.path("/products")

	for _, tc := range []struct {
		query string
		size  int
		total int64
		first string
	}{
		{"", models.DefaultPageSize, 206, ""},
		{"?pageSize=10000&sort=name", models.MaxPageSize, 206, ""},
		{"?page=2&pageSize=3&active=true&q=PANTALLA&sort=-name", 3, 205, "Pantalla 00201"},
		{"?page=2&pageSize=3&active=true&q=PANTALLA&sort=name", 3, 205, "Pantalla 00003"},
		{"?page=9&pageSize=200", 0, 206, ""},
		{"?active=false&q=" + url.QueryEscape("%_"), 1, 1, "Pantalla %_ única"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			page := getPage[models.Product](t, s.app, s.Admin, path+tc.query)
			if len(page.Items) != tc.size || page.Total != tc.total {
				t.Fatalf("items=%d, total=%d, esperado %d y %d", len(page.Items), page.Total, tc.size, tc.total)
			}
			if tc.first != "" && page.Items[0].Name != tc.first {
				t.Errorf("primer producto = %q, esperado %q", page.Items[0].Name, tc.first)
			}
		})
	}

	for _, q := range []string{"?page=0", "?pageSize=-1", "?pageSize=abc", "?sort=unknown", "?active=maybe", "?q=" + strings.Repeat("a", 201)} {
		expect(t, q, s.app.do(s.Admin, http.MethodGet, path+q, nil), http.StatusBadRequest)
	}
	expect(t, "búsqueda de 200 caracteres Unicode", s.app.do(s.Admin, http.MethodGet, path+"?q="+url.QueryEscape(strings.Repeat("á", 200)), nil), http.StatusOK)
	expect(t, "búsqueda de 201 caracteres Unicode", s.app.do(s.Admin, http.MethodGet, path+"?q="+url.QueryEscape(strings.Repeat("á", 201)), nil), http.StatusBadRequest)

	r := s.app.do(s.Admin, http.MethodGet, path+"/options?active=true&q=00200&pageSize=1", nil)
	expect(t, "opciones de productos", r, http.StatusOK)
	var options models.Page[map[string]json.RawMessage]
	r.decode(t, &options)
	if options.Total != 1 || len(options.Items) != 1 || len(options.Items[0]) != 3 ||
		string(options.Items[0]["name"]) != `"Pantalla 00200"` || string(options.Items[0]["isSerialized"]) != "true" ||
		len(options.Items[0]["id"]) == 0 {
		t.Errorf("opción de producto inesperada: %s", r.Body)
	}

	first := s.newProduct(t, map[string]any{"name": "Mismo nombre"})
	second := s.newProduct(t, map[string]any{"name": "Mismo nombre"})
	for page, id := range []string{second, first} {
		result := getPage[models.Product](t, s.app, s.Admin, path+"?q=Mismo+nombre&sort=-name&pageSize=1&page="+strconv.Itoa(page+1))
		if result.Total != 2 || len(result.Items) != 1 || result.Items[0].ID != id {
			t.Fatalf("desempate inestable en página %d: %+v", page+1, result)
		}
	}
}

func TestPaginationMovementsAndOrganizations(t *testing.T) {
	s := newShop(t)
	first := s.newProduct(t, map[string]any{"name": "Producto uno"})
	second := s.newProduct(t, map[string]any{"name": "Producto dos"})
	execPaginationFixture(t, `INSERT INTO inventory_movements
		(organization_id, product_id, type, quantity, previous_stock, current_stock, reason, created_at) VALUES
		(?, ?, 'Entry', 1, 0, 1, 'Control', '2026-11-29'),
		(?, ?, 'Entry', 2, 1, 3, 'Control', '2026-11-29'),
		(?, ?, 'Exit', 1, 3, 2, 'Control', '2026-11-29'),
		(?, ?, 'Entry', 3, 0, 3, 'Control', '2026-11-29')`,
		s.OrgID, first, s.OrgID, first, s.OrgID, first, s.OrgID, second)

	p := getPage[models.Movement](t, s.app, s.Admin, s.path("/inventory/movements")+
		"?productId="+first+"&q=entrada&sort=-quantity&page=2&pageSize=1")
	if p.Total != 2 || len(p.Items) != 1 || p.Items[0].Quantity != 1 || p.Items[0].ProductID != first {
		t.Fatalf("página de movimientos inesperada: %+v", p)
	}

	prefix := "qa-paginacion-" + unique()
	execPaginationFixture(t, `INSERT INTO organizations (name, email, active) VALUES (?, ?, 1), (?, ?, 1), (?, ?, 0)`,
		"Taller Güemes", prefix+"-1@example.com", "Taller Méndez", prefix+"-2@example.com",
		"Taller Zavala", prefix+"-3@example.com")
	platform := s.app.login(t, seedAdminEmail, seedAdminPassword)
	path := "/api/organizations?q=" + prefix + "&sort=-name&page=2&pageSize=1"
	orgs := getPage[models.Organization](t, s.app, platform, path)
	if orgs.Total != 3 || len(orgs.Items) != 1 || orgs.Items[0].Name != "Taller Méndez" {
		t.Fatalf("página de organizaciones inesperada: %+v", orgs)
	}
	orgs = getPage[models.Organization](t, s.app, platform, "/api/organizations?q=GÜEMES&active=true")
	if orgs.Total != 1 || len(orgs.Items) != 1 || orgs.Items[0].Name != "Taller Güemes" {
		t.Fatalf("búsqueda por nombre inesperada: %+v", orgs)
	}
}

func TestPaginationListContracts(t *testing.T) {
	s := newShop(t)
	for _, resource := range []string{
		"categories", "brands", "models", "services", "clients", "suppliers",
		"roles", "users", "purchase-orders", "goods-receipts",
	} {
		t.Run(resource, func(t *testing.T) {
			path := s.path("/" + resource)
			page := getPage[json.RawMessage](t, s.app, s.Admin, path+"?pageSize=1")
			if len(page.Items) > 1 || page.Total < int64(len(page.Items)) {
				t.Fatalf("página inesperada: %+v", page)
			}
			page = getPage[json.RawMessage](t, s.app, s.Admin, path+"?q=sin-coincidencia-qa")
			if len(page.Items) != 0 || page.Total != 0 {
				t.Fatalf("búsqueda sin coincidencias: %+v", page)
			}
		})
	}
}

func TestPaginationAccentInsensitiveSearch(t *testing.T) {
	s := newShop(t)
	// Simula una instalación cuyo catálogo usa una colación que distingue acentos.
	execPaginationFixture(t, "ALTER TABLE brands MODIFY COLUMN name VARCHAR(150) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL")
	t.Cleanup(func() {
		execPaginationFixture(t, "ALTER TABLE brands MODIFY COLUMN name VARCHAR(150) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL")
	})

	label := "Güemes José Ñandú"
	category := s.create(t, "/categories", map[string]string{"name": label})
	brand := s.create(t, "/brands", map[string]string{"name": label})
	decomposed := s.create(t, "/brands", map[string]string{"name": "Gu\u0308emes Jose\u0301 N\u0303andu\u0301 de prueba"})
	model := s.create(t, "/models", map[string]string{"name": label, "brandId": brand})
	service := s.create(t, "/services", map[string]any{"name": label, "retailPrice": 1, "publicPrice": 1, "distributorPrice": 1})
	client := s.create(t, "/clients", map[string]string{"name": label, "phone1": "6621234567"})
	supplier := s.create(t, "/suppliers", map[string]string{"name": label, "phone1": "6621234567", "email": "p" + unique() + "@ejemplo.com"})
	role := s.create(t, "/roles", models.SaveRoleRequest{Name: label, Permissions: []string{models.ViewInventory}})
	user := s.create(t, "/users", map[string]string{
		"name": label, "email": "u" + unique() + "@ejemplo.com", "password": testPassword, "roleId": role,
	})
	product := s.newProduct(t, map[string]any{"name": label, "brandId": brand, "modelIds": []string{model}})
	movement := s.create(t, "/inventory/movements", map[string]any{
		"productId": product, "type": "Entry", "quantity": 1,
	})
	order := s.create(t, "/purchase-orders", models.PurchaseOrderRequest{
		SupplierID: supplier,
		Products:   []models.PurchaseOrderProduct{{ProductID: product, Quantity: 1}},
	})
	receipt := s.create(t, "/goods-receipts", models.GoodsReceiptRequest{PurchaseOrderID: order, Notes: &label})

	platform := s.app.login(t, seedAdminEmail, seedAdminPassword)
	orgResponse := s.app.do(platform, http.MethodPost, "/api/organizations", map[string]string{
		"name": label, "email": "o" + unique() + "@ejemplo.com",
	})
	expect(t, "crear organización", orgResponse, http.StatusCreated)
	var organization models.Organization
	orgResponse.decode(t, &organization)

	assertItem := func(t *testing.T, cookie *http.Cookie, path, id string) {
		t.Helper()
		out := getPage[struct{ ID string }](t, s.app, cookie, path)
		for _, row := range out.Items {
			if row.ID == id {
				return
			}
		}
		t.Fatalf("%s no contiene el registro esperado %s: %+v", path, id, out)
	}

	for _, item := range []struct {
		path string
		id   string
	}{
		{"/categories", category}, {"/brands", brand}, {"/brands", decomposed},
		{"/models", model}, {"/services", service}, {"/clients", client}, {"/suppliers", supplier},
		{"/roles", role}, {"/users", user}, {"/products", product}, {"/products/options", product},
		{"/inventory/movements", movement}, {"/purchase-orders", order}, {"/goods-receipts", receipt},
	} {
		t.Run(item.path+"/"+item.id, func(t *testing.T) {
			for _, term := range []string{"guemes", "JOSE", "nandu", "GU\u0308EMES"} {
				assertItem(t, s.Admin, s.path(item.path)+"?q="+url.QueryEscape(term), item.id)
			}
		})
	}

	for _, term := range []string{"guemes", "JOSE", "nandu"} {
		assertItem(t, platform, "/api/organizations?q="+url.QueryEscape(term), organization.ID)
	}
	assertItem(t, s.Admin, s.path("/products?name=guemes&model=nandu"), product)
}

func TestPaginationScale(t *testing.T) {
	if os.Getenv("HOOK_TEST_PAGINATION_SCALE") != "1" {
		t.Skip("usar HOOK_TEST_PAGINATION_SCALE=1 para sembrar 20 000 productos y 100 000 movimientos")
	}
	s := newShop(t)
	seedPaginationProducts(t, s.OrgID, 20_000)
	execPaginationFixture(t, `INSERT INTO inventory_movements
		(organization_id, product_id, type, quantity, previous_stock, current_stock, reason, created_at)
		SELECT p.organization_id, p.id, 'Entry', 1, n, n+1, 'Entrada por ajuste de inventario',
			TIMESTAMPADD(SECOND, MOD(p.id*5+n, 100000), '2026-11-29 00:00:00')
		FROM products p CROSS JOIN (SELECT 1 AS n UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4 UNION ALL SELECT 5) AS steps
		WHERE p.organization_id = ?`, s.OrgID)

	server := httptest.NewServer(s.app.router)
	t.Cleanup(server.Close)
	client := server.Client()
	for _, tc := range []struct {
		path  string
		total int64
	}{
		{"/products", 20_000},
		{"/inventory/movements", 100_000},
	} {
		t.Run(tc.path, func(t *testing.T) {
			const samples = 5
			for _, query := range []string{"", "?pageSize=1000"} {
				path := s.path(tc.path + query)
				var sum, longest time.Duration
				var bytes int
				for i := 0; i <= samples; i++ {
					req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
					if err != nil {
						t.Fatal(err)
					}
					req.AddCookie(s.Admin)
					start := time.Now()
					r, err := client.Do(req)
					if err != nil {
						t.Fatal(err)
					}
					body, err := io.ReadAll(r.Body)
					r.Body.Close()
					elapsed := time.Since(start)
					if err != nil || r.StatusCode != http.StatusOK {
						t.Fatalf("GET %s: status=%d, error=%v, cuerpo=%s", path, r.StatusCode, err, body)
					}
					var p models.Page[json.RawMessage]
					if err := json.Unmarshal(body, &p); err != nil {
						t.Fatal(err)
					}
					size := models.DefaultPageSize
					if query != "" {
						size = models.MaxPageSize
					}
					bytes = max(bytes, len(body))
					if p.Total != tc.total || len(p.Items) != size || bytes >= 200_000 {
						t.Fatalf("total=%d, items=%d, bytes=%d", p.Total, len(p.Items), bytes)
					}
					if i > 0 {
						sum += elapsed
						longest = max(longest, elapsed)
					}
				}
				t.Logf("%s%s: %d bytes, media de %d peticiones %s, máxima %s",
					tc.path, query, bytes, samples, sum/samples, longest)
			}
		})
	}
}
