package models

import (
	_ "embed"
	"strings"
	"sync"
)

const (
	// minPasswordLen vale para las contraseñas nuevas; las ya guardadas siguen sirviendo.
	minPasswordLen = 12
	// maxPasswordBytes — bcrypt no admite más.
	maxPasswordBytes = 72
)

//go:embed common_passwords.txt
var commonPasswordsFile string

var commonPasswords = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(commonPasswordsFile, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "# ") {
			out[line] = true
		}
	}
	return out
})

// ValidatePassword — mínimo 12 caracteres y que no sea de las más usadas. No se
// piden letras, números ni símbolos: el largo y la lista protegen más.
func ValidatePassword(p string) error {
	if runeLen(p) < minPasswordLen {
		return Invalid("La contraseña debe tener al menos %d caracteres.", minPasswordLen)
	}
	if len(p) > maxPasswordBytes {
		return Invalid("La contraseña no puede pasar de %d bytes (cada acento o emoji ocupa más de uno).", maxPasswordBytes)
	}
	if commonPasswords()[strings.ToLower(strings.TrimSpace(p))] {
		return Invalid("Esa contraseña es de las más usadas y se adivina fácil. Elige otra.")
	}
	return nil
}
