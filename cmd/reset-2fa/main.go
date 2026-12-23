// Command reset-2fa quita la verificación en dos pasos de una cuenta y cierra sus
// sesiones. Es para cuando nadie puede entrar a restablecerla desde la app (p. ej.
// la cuenta raíz perdió su teléfono y sus códigos de respaldo). Usa la base de las
// mismas variables que la app:
//
//	MYSQL_PUBLIC_URL=mysql://... go run ./cmd/reset-2fa correo@ejemplo.com
//
// La contraseña no cambia. Si la verificación es obligatoria para la cuenta, se
// configura de nuevo en el siguiente inicio de sesión.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"

	"hook-repair/db"
	"hook-repair/models"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("uso: go run ./cmd/reset-2fa <correo>")
	}
	db.Connect()
	defer db.DB.Close()
	if err := models.ResetTwoFactorByEmail(args[0]); err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return fmt.Errorf("no hay ninguna cuenta con el correo %s", args[0])
		}
		return fmt.Errorf("no se pudo restablecer: %w", err)
	}
	log.Printf("Verificación en dos pasos restablecida para %s.", args[0])
	return nil
}
