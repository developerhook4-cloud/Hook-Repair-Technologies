package models

import (
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	for _, tc := range []struct {
		name, password, want string
	}{
		{"11 caracteres", "abcdefghijk", "al menos 12"},
		{"12 caracteres con acentos", "ñandúñandúña", ""},
		{"frase sin números", "caballo grapa pila", ""},
		{"solo números", "830174629518", ""},
		{"72 bytes", strings.Repeat("aB3-", 18), ""},
		{"73 bytes", strings.Repeat("aB3-", 18) + "x", "72 bytes"},
		{"de las más usadas", "qwerty123456", "más usadas"},
		{"de las más usadas, en mayúsculas", "QWERTY123456", "más usadas"},
		{"propia de la app", "HookRepair2026", "más usadas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.password)
			if tc.want == "" && err != nil {
				t.Fatalf("debía aceptarse: %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("error = %v, quiero uno con %q", err, tc.want)
			}
		})
	}
}

func TestListaDeContrasenasComunes(t *testing.T) {
	if n := len(commonPasswords()); n < 5000 {
		t.Fatalf("la lista trae %d contraseñas, quiero al menos 5000", n)
	}
}
