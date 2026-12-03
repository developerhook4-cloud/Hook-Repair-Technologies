package main

import (
	"net/http"
	"strings"
	"testing"
)

// Pruebas de integración de KAN-165 (cambiar email exige contraseña actual,
// invalida otras sesiones y cuenta para el limitador) y del tope de nombre de
// KAN-160.

func perfilBody(name, email string, oldPassword *string) map[string]any {
	return map[string]any{"name": name, "email": email, "oldPassword": oldPassword}
}

func TestCambiarEmailSinPasswordDa400(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, email, c := s.basico(t)
	nuevo := "nuevo" + unique() + "@ejemplo.com"

	r := a.do(c, "PUT", "/api/users/me", perfilBody("Persona", nuevo, nil))
	expect(t, "email sin contraseña", r, http.StatusBadRequest)
	vacia := "  "
	r = a.do(c, "PUT", "/api/users/me", perfilBody("Persona", nuevo, &vacia))
	expect(t, "email con contraseña vacía", r, http.StatusBadRequest)
	mala := "incorrecta"
	r = a.do(c, "PUT", "/api/users/me", perfilBody("Persona", nuevo, &mala))
	expect(t, "email con contraseña incorrecta", r, http.StatusBadRequest)
	if !strings.Contains(r.String(), "La contraseña actual es incorrecta.") {
		t.Errorf("mensaje inesperado: %s", r)
	}
	// El email no cambió: el login con el original sigue valiendo.
	a.login(t, email, testPassword)
	// Cambiar solo el nombre no pide contraseña.
	r = a.do(c, "PUT", "/api/users/me", perfilBody("Otro nombre", email, nil))
	expect(t, "solo nombre", r, http.StatusOK)
}

func TestCambiarEmailConPasswordOKYCaenOtrasSesiones(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, email, c1 := s.basico(t)
	otroDispositivo := a.login(t, email, testPassword)
	nuevo := "nuevo" + unique() + "@ejemplo.com"

	ok := testPassword
	r := a.do(c1, "PUT", "/api/users/me", perfilBody("Persona", nuevo, &ok))
	expect(t, "cambiar email", r, http.StatusOK)

	expect(t, "otro dispositivo cae", resp{Code: a.meStatus(otroDispositivo)}, http.StatusUnauthorized)
	fresca := sessionCookie(r)
	if fresca == nil {
		t.Fatal("se esperaba la cookie renovada del propio usuario")
	}
	expect(t, "sesión actual renovada", resp{Code: a.meStatus(fresca)}, http.StatusOK)
	a.login(t, nuevo, testPassword)
}

func TestOldPasswordFallidoCuentaParaLimitador429(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, email, c := s.basico(t)
	nuevo := "nuevo" + unique() + "@ejemplo.com"
	mala := "incorrecta"

	for i := 0; i < 5; i++ {
		r := a.do(c, "PUT", "/api/users/me", perfilBody("Persona", nuevo, &mala))
		expect(t, "intento fallido", r, http.StatusBadRequest)
	}
	// Con el tope alcanzado, ni la contraseña correcta pasa.
	ok := testPassword
	r := a.do(c, "PUT", "/api/users/me", perfilBody("Persona", nuevo, &ok))
	expect(t, "bloqueado", r, http.StatusTooManyRequests)
	// Cambiar solo el nombre no toca credenciales: el bloqueo no lo impide.
	r = a.do(c, "PUT", "/api/users/me", perfilBody("Otro nombre", email, nil))
	expect(t, "solo nombre con bloqueo", r, http.StatusOK)
	// El bloqueo es del par email+IP: el login desde otra IP sigue entrando.
	if rec := a.loginRaw("198.51.100.99", email, testPassword); rec.Code != http.StatusOK {
		t.Fatalf("login desde otra IP: %d, quiero 200", rec.Code)
	}
}

func TestPerfilNombreMax150(t *testing.T) {
	s := newShop(t)
	a := s.app
	_, email, c := s.basico(t)

	largo := strings.Repeat("ñ", 151) // 151 caracteres (302 bytes)
	r := a.do(c, "PUT", "/api/users/me", perfilBody(largo, email, nil))
	expect(t, "nombre de 151", r, http.StatusBadRequest)
	if !strings.Contains(r.String(), "150") {
		t.Errorf("el mensaje debía mencionar el límite: %s", r)
	}
	justo := strings.Repeat("ñ", 150)
	r = a.do(c, "PUT", "/api/users/me", perfilBody(justo, email, nil))
	expect(t, "nombre de 150", r, http.StatusOK)
}
