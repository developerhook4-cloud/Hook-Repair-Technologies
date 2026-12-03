package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// Pruebas de integración de KAN-155: el límite de login cuenta por email+IP y la
// IP del cliente no se puede falsear con X-Forwarded-For sin proxy de confianza.

// loginConEncabezados — login desde una IP de conexión con encabezados extra.
func (a *testApp) loginConEncabezados(ip, email, password string, headers map[string]string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testOrigin)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.RemoteAddr = ip + ":40000"
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func TestLoginBloqueoNoAfectaAVictimaDesdeOtraIP(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, victima, _ := s.basico(t)

	// El atacante agota los intentos del par victima+IP del atacante.
	for i := 0; i < 5; i++ {
		if rec := a.loginRaw("203.0.113.50", victima, "mala"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("fallo %d: %d", i+1, rec.Code)
		}
	}
	if rec := a.loginRaw("203.0.113.50", victima, "mala"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("atacante bloqueado: %d, quiero 429", rec.Code)
	}
	// La víctima real, desde su IP, entra.
	if rec := a.loginRaw("203.0.113.51", victima, testPassword); rec.Code != http.StatusOK {
		t.Fatalf("víctima desde otra IP: %d %s, quiero 200", rec.Code, rec.Body.String())
	}
}

func TestLoginTopeGlobalPorEmailContraAtaqueDistribuido(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, victima, _ := s.basico(t)
	// 50 fallos desde 50 IP distintas (ninguna llega a su tope propio).
	for i := 0; i < 50; i++ {
		ip := "198.18.1." + strconv.Itoa(i+1)
		if rec := a.loginRaw(ip, victima, "mala"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("fallo %d: %d", i+1, rec.Code)
		}
	}
	if rec := a.loginRaw("198.18.2.1", victima, testPassword); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("tope global del email: %d, quiero 429", rec.Code)
	}
}

func TestXForwardedForIgnoradoSinProxyDeConfianza(t *testing.T) {
	s := newShop(t)
	a := s.app
	ip := "203.0.113.60"
	// Rotar X-Forwarded-For no da intentos nuevos: la IP que cuenta es la de la conexión.
	for i := 0; i < 20; i++ {
		h := map[string]string{"X-Forwarded-For": "10.9.8." + strconv.Itoa(i+1)}
		if rec := a.loginConEncabezados(ip, "x"+unique()+"@ejemplo.com", "mala", h); rec.Code != http.StatusUnauthorized {
			t.Fatalf("fallo %d: %d", i+1, rec.Code)
		}
	}
	h := map[string]string{"X-Forwarded-For": "10.9.9.99"}
	if rec := a.loginConEncabezados(ip, "x"+unique()+"@ejemplo.com", "mala", h); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("IP bloqueada pese a X-Forwarded-For distinto: %d, quiero 429", rec.Code)
	}
}
