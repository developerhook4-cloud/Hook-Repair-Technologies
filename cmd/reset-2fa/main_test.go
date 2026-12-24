package main

import (
	"os"
	"strings"
	"testing"
)

func TestRunValidaArgumentos(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"a", "b"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "uso:") {
			t.Errorf("run(%q): err=%v, se esperaba el mensaje de uso", args, err)
		}
	}
}

// Lo que hace con una cuenta que existe lo prueba dos_pasos_test.go (ResetTwoFactorByEmail).
func TestRunConBaseSinTablasFalla(t *testing.T) {
	admin := os.Getenv("HOOK_TEST_MYSQL")
	if admin == "" {
		t.Skip("HOOK_TEST_MYSQL no está definida: se salta la prueba con MySQL")
	}
	credentials, host, _ := strings.Cut(strings.TrimSuffix(admin, ")/"), "@tcp(")
	t.Setenv("MYSQL_PUBLIC_URL", "")
	t.Setenv("MYSQL_URL", "mysql://"+credentials+"@"+host+"/information_schema")
	if err := run([]string{"nadie@ejemplo.com"}); err == nil || !strings.Contains(err.Error(), "no se pudo restablecer") {
		t.Errorf("err = %v", err)
	}
}
