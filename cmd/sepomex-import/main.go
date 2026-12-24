// Command sepomex-import carga el catálogo SEPOMEX de códigos postales
// (KAN-102) en la base configurada por las mismas variables que la app
// (MYSQL_PUBLIC_URL, MYSQL_URL o MYSQLHOST/MYSQLPORT/...). Sirve para llenar
// la base de Railway sin subir el archivo al repositorio:
//
//	MYSQL_PUBLIC_URL=mysql://... go run ./cmd/sepomex-import db/data/sepomex.tsv.gz
//
// Si postal_codes ya tiene filas no hace nada.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"hook-repair/db"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

// run hace la importación; args son los argumentos sin el nombre del programa.
func run(args []string) error {
	if len(args) != 1 {
		return errors.New("uso: go run ./cmd/sepomex-import <sepomex.tsv.gz>")
	}
	f, err := os.Open(args[0]) // #nosec G304 G703 -- la ruta la escribe quien corre el comando.
	if err != nil {
		return err
	}
	defer f.Close()

	db.Connect()
	defer db.DB.Close()
	db.EnsureSchema()

	start := time.Now()
	n, err := db.LoadPostalFile(f)
	if err != nil {
		return fmt.Errorf("no se pudo cargar el catálogo: %w", err)
	}
	if n == 0 {
		log.Print("postal_codes ya tenía datos; no se cargó nada.")
		return nil
	}
	log.Printf("Catálogo cargado: %d filas en %s.", n, time.Since(start).Round(time.Millisecond))
	return nil
}
