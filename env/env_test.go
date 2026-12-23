package env

import "testing"

func TestName(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "")
	t.Setenv("RAILWAY_ENVIRONMENT", "")
	t.Setenv("APP_ENV", "")
	if got := Name(); got != "local" {
		t.Fatalf("entorno sin configurar = %q", got)
	}

	t.Setenv("APP_ENV", " pruebas ")
	if got := Name(); got != "pruebas" {
		t.Fatalf("entorno de la aplicación = %q", got)
	}

	t.Setenv("RAILWAY_ENVIRONMENT", "staging")
	if got := Name(); got != "staging" {
		t.Fatalf("entorno de Railway = %q", got)
	}

	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "Vista previa")
	if got := Name(); got != "Vista previa" {
		t.Fatalf("nombre de entorno de Railway = %q", got)
	}
}
