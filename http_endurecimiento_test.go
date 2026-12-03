package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// getHeaders hace un GET con encabezados extra y devuelve la respuesta cruda.
func getHeaders(a *testApp, path string, headers map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

// bigBody arma un JSON válido de más de 1 MiB.
func bigBody() map[string]any {
	return map[string]any{"name": strings.Repeat("a", 1<<20+10)}
}

// chunked envía el cuerpo sin Content-Length (lo corta MaxBytesReader al leer).
func chunked(t *testing.T, a *testApp, method, path string, cookie *http.Cookie, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.ContentLength = -1
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func TestCuerpoMayorA1MiBDa413(t *testing.T) {
	s := newShop(t)
	a := s.app

	// Login sin sesión: el límite es global.
	expect(t, "login con cuerpo grande", a.do(nil, "POST", "/api/auth/login", bigBody()), http.StatusRequestEntityTooLarge)

	id := s.create(t, "/categories", map[string]any{"name": "Categoría " + unique()})
	expect(t, "PUT de catálogo con cuerpo grande", a.do(s.Admin, "PUT", s.path("/categories/"+id), bigBody()), http.StatusRequestEntityTooLarge)

	rec := chunked(t, a, "PUT", s.path("/categories/"+id), s.Admin, bigBody())
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("PUT chunked: quiero 413 y llegó %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "demasiado grande") {
		t.Errorf("mensaje inesperado: %s", rec.Body.String())
	}
}

func TestPATCHStatusCuerpoGrandeDa413(t *testing.T) {
	s := newShop(t)
	id := s.create(t, "/categories", map[string]any{"name": "Categoría " + unique()})
	rec := chunked(t, s.app, "PATCH", s.path("/categories/"+id+"/status"), s.Admin, bigBody())
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("PATCH status grande: quiero 413 y llegó %d %s", rec.Code, rec.Body.String())
	}
}

func TestGzipEnStaticYAPI(t *testing.T) {
	a := app(t)
	gz := map[string]string{"Accept-Encoding": "gzip"}

	rec := getHeaders(a, "/static/js/core/ui.js", gz, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Errorf("static sin gzip: %d %v", rec.Code, rec.Header())
	}

	cookie := a.login(t, seedAdminEmail, seedAdminPassword)
	rec = getHeaders(a, "/api/auth/me", gz, cookie)
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("API sin gzip: %d %v", rec.Code, rec.Header())
	}

	// Sin Accept-Encoding no se comprime.
	if rec = getHeaders(a, "/static/js/core/ui.js", nil, nil); rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("no debía comprimir: %v", rec.Header())
	}
	// Fuentes ya comprimidas: se excluyen.
	if rec = getHeaders(a, "/static/fonts/Inter-Bold.woff2", gz, nil); rec.Code != 200 || rec.Header().Get("Content-Encoding") != "" {
		t.Errorf("woff2 no debía comprimirse: %d %v", rec.Code, rec.Header())
	}
}

func TestCacheControlStaticVersionado(t *testing.T) {
	a := app(t)
	rec := getHeaders(a, "/static/js/core/ui.js?v=abc123", nil, nil)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("con ?v=: Cache-Control = %q", got)
	}
	rec = getHeaders(a, "/static/js/core/ui.js", nil, nil)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Errorf("sin ?v=: Cache-Control = %q", got)
	}
}

func TestPaginasHTMLNoStore(t *testing.T) {
	a := app(t)
	cookie := a.login(t, seedAdminEmail, seedAdminPassword)
	for path, ck := range map[string]*http.Cookie{"/dashboard": cookie, "/login": nil} {
		rec := getHeaders(a, path, nil, ck)
		if rec.Code != 200 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q", path, got)
		}
	}
	if got := getHeaders(a, "/api/auth/me", nil, cookie).Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("/api/auth/me: Cache-Control = %q", got)
	}
}

func TestTemplatesUsanAssetVersionado(t *testing.T) {
	a := app(t)
	cookie := a.login(t, seedAdminEmail, seedAdminPassword)
	body := getHeaders(a, "/dashboard", nil, cookie).Body.String()
	for _, want := range []string{"/static/js/core/ui.js?v=", "/static/css/base.css?v=", "/static/js/dashboard/dashboard.js?v="} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard no contiene %q", want)
		}
	}
	login := getHeaders(a, "/login", nil, nil).Body.String()
	for _, want := range []string{"/static/js/auth/login.js?v=", "/static/css/auth/login.css?v="} {
		if !strings.Contains(login, want) {
			t.Errorf("login no contiene %q", want)
		}
	}
}

func TestTestsJSNoSeSirven(t *testing.T) {
	rec := getHeaders(app(t), "/static/js/core/ui.test.js", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("ui.test.js: quiero 404 y llegó %d", rec.Code)
	}
}

func TestStaticInexistenteDa404(t *testing.T) {
	rec := getHeaders(app(t), "/static/no/existe.js", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("static inexistente: quiero 404 y llegó %d (%s)", rec.Code, rec.Header().Get("Location"))
	}
}
