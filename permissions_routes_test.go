package main

import (
	"net/http"
	"strings"
	"testing"

	"hook-repair/models"
)

func TestCatalogViewAllowsBrandsAndModels(t *testing.T) {
	s := newShop(t)
	roleID := s.newRole(t, "Consulta catalogos", models.ViewCatalogs)
	_, _, user := s.newUser(t, roleID)

	for _, page := range []string{
		"/settings/inventory/brands",
		"/settings/inventory/models",
	} {
		response := s.app.do(user, "GET", page, nil)
		expect(t, page, response, http.StatusOK)

		body := string(response.Body)
		if !strings.Contains(body, "/settings/inventory/brands") ||
			!strings.Contains(body, "/settings/inventory/models") {
			t.Errorf("%s: faltan Marcas o Modelos en el menú", page)
		}
	}

	for _, endpoint := range []string{"/brands", "/models"} {
		response := s.app.do(user, "GET", s.path(endpoint), nil)
		expect(t, endpoint, response, http.StatusOK)
	}
}

func TestPagePermissionsDenyUnauthorizedAccess(t *testing.T) {
	s := newShop(t)
	roleID := s.newRole(t, "Solo POS", models.ViewPos)
	_, _, user := s.newUser(t, roleID)

	expect(t, "punto de venta", s.app.do(user, "GET", "/point-of-sale", nil), http.StatusOK)

	for _, page := range []string{
		"/repairs",
		"/reports",
		"/settings/repairs/statuses",
		"/settings/inventory/brands",
		"/settings/inventory/models",
		"/inventory/products",
	} {
		response := s.app.do(user, "GET", page, nil)
		expect(t, page, response, http.StatusFound)

		if location := response.Hdr.Get("Location"); location != "/dashboard?denied=1" {
			t.Errorf("%s: redirección = %q; se esperaba aviso en dashboard", page, location)
		}
	}

	response := s.app.do(user, "GET", "/dashboard?denied=1", nil)
	expect(t, "dashboard con aviso", response, http.StatusOK)

	body := string(response.Body)
	if !strings.Contains(body, "No tienes permiso para acceder a esa sección.") {
		t.Error("el dashboard no muestra el aviso de permiso insuficiente")
	}
	if strings.Contains(body, `href="/inventory" class="btn btn--primary"`) {
		t.Error("el dashboard muestra el enlace a inventario sin permiso")
	}
}
