package main

import (
	"net/http"
	"testing"

	"hook-repair/db"
)

func TestPublicResourcesSkipSessionQuery(t *testing.T) {
	a := app(t)
	cookie := a.login(t, seedAdminEmail, seedAdminPassword)

	// Com_select se mide por conexión. Un pool separado aísla el contador
	// del resto de las pruebas y limita la prueba a una sola conexión.
	original := db.DB
	var database string
	if err := original.QueryRow(`SELECT DATABASE()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	if err := db.ConnectDSN(adminDSN + database); err != nil {
		t.Fatal(err)
	}
	pool := db.DB
	t.Cleanup(func() {
		db.DB = original
		pool.Close()
	})
	pool.SetMaxOpenConns(1)

	selectCount := func(t *testing.T) uint64 {
		t.Helper()
		var name string
		var count uint64
		if err := pool.QueryRow(`SHOW SESSION STATUS LIKE 'Com_select'`).Scan(&name, &count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	for _, req := range []struct{ method, path string }{
		{http.MethodGet, "/static/js/core/ui.js"},
		{http.MethodHead, "/static/js/core/ui.js"},
		{http.MethodGet, "/favicon.ico"},
		{http.MethodGet, "/health"},
	} {
		t.Run(req.method+" "+req.path, func(t *testing.T) {
			before := selectCount(t)
			r := a.do(cookie, req.method, req.path, nil)
			expect(t, "recurso público con cookie válida", r, http.StatusOK)
			if got := r.Hdr.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("cabecera de seguridad = %q, se esperaba nosniff", got)
			}
			if after := selectCount(t); after != before {
				t.Errorf("el recurso público ejecutó SELECT en MySQL: %d antes, %d después", before, after)
			}
		})
	}

	before := selectCount(t)
	expect(t, "API con cookie válida", a.do(cookie, http.MethodGet, "/api/auth/me", nil), http.StatusOK)
	if after := selectCount(t); after != before+1 {
		t.Errorf("la API debía ejecutar un SELECT de sesión: %d antes, %d después", before, after)
	}
	expect(t, "página con cookie válida", a.do(cookie, http.MethodGet, "/dashboard", nil), http.StatusOK)
}
