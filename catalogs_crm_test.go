package main

import (
	"net/http"
	"strings"
	"testing"

	"hook-repair/db"
)

func TestBrandDeleteImpact(t *testing.T) {
	s := newShop(t)
	brand := s.create(t, "/brands", map[string]any{"name": "Marca " + unique()})
	path := s.path("/brands/" + brand)
	newModel := func(brandID string) string {
		return s.create(t, "/models", map[string]any{"name": "Modelo " + unique(), "brandId": brandID})
	}
	modelPath := func(id string) string { return s.path("/models/" + id) }
	count := func(want int) {
		t.Helper()
		r := s.app.do(s.Admin, http.MethodGet, path+"/delete-impact", nil)
		expect(t, "consultar impacto de la baja", r, http.StatusOK)
		var impact struct{ ModelCount *int }
		r.decode(t, &impact)
		if impact.ModelCount == nil || *impact.ModelCount != want {
			t.Fatalf("se esperaban %d modelos afectados: %s", want, r)
		}
	}
	count(0)
	active := newModel(brand)
	inactive := newModel(brand)
	deleted := newModel(brand)
	otherBrand := s.create(t, "/brands", map[string]any{"name": "Otra marca " + unique()})
	unrelated := newModel(otherBrand)
	expect(t, "desactivar modelo", s.app.do(s.Admin, http.MethodPatch, modelPath(inactive)+"/status", map[string]bool{"active": false}), http.StatusOK)
	expect(t, "baja previa de un modelo", s.app.do(s.Admin, http.MethodDelete, modelPath(deleted), nil), http.StatusOK)
	count(2)

	added := newModel(brand)
	stale := s.app.do(s.Admin, http.MethodDelete, path+"?modelCount=2", nil)
	expect(t, "confirmación con conteo anterior", stale, http.StatusConflict)
	if !strings.Contains(stale.String(), "cantidad de modelos asociados cambió") {
		t.Errorf("el conflicto debería explicar qué cambió: %s", stale)
	}
	count(3)
	for _, id := range []string{active, inactive, added} {
		expect(t, "conservar modelo tras el conflicto", s.app.do(s.Admin, http.MethodGet, modelPath(id), nil), http.StatusOK)
	}
	expect(t, "baja con conteo vigente", s.app.do(s.Admin, http.MethodDelete, path+"?modelCount=3", nil), http.StatusOK)
	expect(t, "marca eliminada", s.app.do(s.Admin, http.MethodGet, path+"/delete-impact", nil), http.StatusNotFound)
	for _, id := range []string{active, inactive, added} {
		expect(t, "modelo eliminado en cascada", s.app.do(s.Admin, http.MethodGet, modelPath(id), nil), http.StatusNotFound)
	}
	expect(t, "modelo de otra marca conservado", s.app.do(s.Admin, http.MethodGet, modelPath(unrelated), nil), http.StatusOK)
}

func TestCatalogRecordsCanBeReactivated(t *testing.T) {
	s := newShop(t)
	brand := s.create(t, "/brands", map[string]any{"name": "Marca " + unique()})
	category := s.create(t, "/categories", map[string]any{"name": "Categoría " + unique()})
	model := s.create(t, "/models", map[string]any{"name": "Modelo " + unique(), "brandId": brand})
	for _, path := range []string{"/brands/" + brand, "/categories/" + category, "/models/" + model} {
		t.Run(path, func(t *testing.T) {
			for _, active := range []bool{false, true} {
				expect(t, "cambiar estado", s.app.do(s.Admin, http.MethodPatch, s.path(path+"/status"),
					map[string]bool{"active": active}), http.StatusOK)
				r := s.app.do(s.Admin, http.MethodGet, s.path(path), nil)
				expect(t, "leer registro tras cambiar estado", r, http.StatusOK)
				var record struct{ Active *bool }
				r.decode(t, &record)
				if record.Active == nil || *record.Active != active {
					t.Errorf("se esperaba active=%t: %s", active, r)
				}
			}
		})
	}
}

func TestModelCannotBeReactivatedWithInactiveBrand(t *testing.T) {
	s := newShop(t)
	brand := s.create(t, "/brands", map[string]any{"name": "Marca " + unique()})
	model := s.create(t, "/models", map[string]any{"name": "Modelo " + unique(), "brandId": brand})
	setStatus := func(path string, active bool) resp {
		return s.app.do(s.Admin, http.MethodPatch, s.path(path+"/status"), map[string]bool{"active": active})
	}
	expect(t, "desactivar modelo", setStatus("/models/"+model, false), http.StatusOK)
	expect(t, "desactivar marca", setStatus("/brands/"+brand, false), http.StatusOK)

	r := setStatus("/models/"+model, true)
	expect(t, "reactivar modelo con marca inactiva", r, http.StatusConflict)
	if !strings.Contains(r.String(), "Reactiva primero la marca") {
		t.Errorf("el conflicto debería pedir reactivar la marca: %s", r)
	}

	expect(t, "reactivar marca", setStatus("/brands/"+brand, true), http.StatusOK)
	expect(t, "reactivar modelo con marca activa", setStatus("/models/"+model, true), http.StatusOK)
}

func TestCRMContactIdentity(t *testing.T) {
	s := newShop(t)
	other := newShop(t)
	for _, tc := range []struct {
		resource, key, initial, equivalent, different, detail string
	}{
		{"suppliers", "email", "ventas@example.com", "VENTAS@EXAMPLE.COM", "otro@example.com", "nombre y correo electrónico"},
		{"clients", "phone1", "6624447788", "(662) 444-7788", "6625550101", "nombre y teléfono principal"},
	} {
		t.Run(tc.resource, func(t *testing.T) {
			endpoint := "/" + tc.resource
			body := func(name, key string) map[string]any {
				fields := map[string]any{"name": name, "phone1": "6624447788", "email": "ventas@example.com"}
				fields[tc.key] = key
				return fields
			}
			first := body("Güemes Refacciones", tc.initial)
			same := body("  GUEMES Refacciones  ", tc.equivalent)
			id := s.create(t, endpoint, first)
			sameName := s.create(t, endpoint, body("Güemes Refacciones", tc.different))
			s.create(t, endpoint, body("Refacciones del Norte", tc.initial))
			other.create(t, endpoint, same)

			assertConflict := func(method, path string) {
				t.Helper()
				r := s.app.do(s.Admin, method, s.path(path), same)
				expect(t, "rechazar el contacto duplicado", r, http.StatusConflict)
				if !strings.Contains(r.String(), tc.detail) {
					t.Errorf("el conflicto debería indicar los campos duplicados: %s", r)
				}
			}
			assertConflict(http.MethodPost, endpoint)
			assertConflict(http.MethodPut, endpoint+"/"+sameName)
			expect(t, "editar el mismo contacto", s.app.do(s.Admin, http.MethodPut, s.path(endpoint+"/"+id), first), http.StatusOK)
			expect(t, "desactivar contacto", s.app.do(s.Admin, http.MethodPatch, s.path(endpoint+"/"+id+"/status"),
				map[string]bool{"active": false}), http.StatusOK)
			assertConflict(http.MethodPost, endpoint)
			expect(t, "eliminar contacto", s.app.do(s.Admin, http.MethodDelete, s.path(endpoint+"/"+id), nil), http.StatusOK)
			s.create(t, endpoint, same)
		})
	}
}

func TestCRMRejectsConcurrentDuplicateContacts(t *testing.T) {
	s := newShop(t)
	for _, resource := range []string{"clients", "suppliers"} {
		t.Run(resource, func(t *testing.T) {
			const requests = 6
			start := make(chan struct{})
			results := make(chan resp, requests)
			path := s.path("/" + resource)
			payload := map[string]any{"name": "Contacto nuevo", "phone1": "6625550101", "email": "ventas@example.com"}
			for range requests {
				go func() {
					<-start
					results <- s.app.do(s.Admin, http.MethodPost, path, payload)
				}()
			}
			close(start)
			successes := 0
			for range requests {
				r := <-results
				if r.Code == http.StatusCreated {
					successes++
				} else {
					expect(t, "creación concurrente duplicada", r, http.StatusConflict)
				}
			}
			if successes != 1 {
				t.Errorf("se esperaba un solo contacto creado, llegaron %d respuestas exitosas", successes)
			}
		})
	}
}

func TestCRMLegacyDuplicateCanBeEdited(t *testing.T) {
	s := newShop(t)
	body := map[string]any{"name": "Proveedor histórico", "phone1": "6625550101", "email": "historico@example.com"}
	id := s.create(t, "/suppliers", body)
	// Simula un duplicado guardado antes de la validación.
	if _, err := db.DB.Exec(`INSERT INTO suppliers (organization_id, name, phone1, email)
		SELECT organization_id, name, phone1, email FROM suppliers WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	body["phone1"] = "6625550102"
	expect(t, "editar un campo fuera de la identidad", s.app.do(s.Admin, http.MethodPut, s.path("/suppliers/"+id), body), http.StatusOK)
	expect(t, "rechazar una tercera copia", s.app.do(s.Admin, http.MethodPost, s.path("/suppliers"), body), http.StatusConflict)
	var count int
	if err := db.DB.QueryRow(`SELECT COUNT(*) FROM suppliers WHERE organization_id = ? AND email = ?`, s.OrgID, body["email"]).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("se esperaban dos proveedores históricos, se encontraron %d", count)
	}
}

func TestClientNameLimit(t *testing.T) {
	s := newShop(t)
	body := func(length int) map[string]any {
		return map[string]any{"name": strings.Repeat("ñ", length), "phone1": "6621234567"}
	}
	expect(t, "alta con 151 caracteres", s.app.do(s.Admin, http.MethodPost, s.path("/clients"), body(151)), http.StatusBadRequest)
	id := s.create(t, "/clients", body(150))
	expect(t, "edición con 151 caracteres", s.app.do(s.Admin, http.MethodPut, s.path("/clients/"+id), body(151)), http.StatusBadRequest)
}
