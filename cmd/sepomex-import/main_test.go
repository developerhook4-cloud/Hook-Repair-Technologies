package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"hook-repair/db"
)

func TestRunValidaArgumentos(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"a", "b"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "uso:") {
			t.Errorf("run(%q): err=%v, se esperaba el mensaje de uso", args, err)
		}
	}
}

func TestRunArchivoInexistente(t *testing.T) {
	if err := run([]string{t.TempDir() + "/no-existe.tsv"}); err == nil {
		t.Fatal("se esperaba un error por el archivo inexistente")
	}
}

// mysqlURL convierte "user:pass@tcp(host:port)/db" en "mysql://user:pass@host:port/db".
func mysqlURL(dsn string) string {
	at := strings.LastIndex(dsn, "@tcp(")
	hostPort, dbname, _ := strings.Cut(dsn[at+len("@tcp("):], ")/")
	return "mysql://" + dsn[:at] + "@" + hostPort + "/" + dbname
}

func TestRunImportaElCatalogo(t *testing.T) {
	admin := os.Getenv("HOOK_TEST_MYSQL")
	if admin == "" {
		t.Skip("HOOK_TEST_MYSQL no está definida: se salta la prueba con MySQL")
	}
	if err := db.ConnectDSN(admin); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("hook_test_sepomex_%d", time.Now().UnixNano())
	if _, err := db.DB.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.ConnectDSN(admin); err == nil {
			db.DB.Exec("DROP DATABASE IF EXISTS `" + name + "`")
			db.DB.Close()
		}
	})
	db.DB.Close()
	// run abre su propia conexión con las mismas variables que la app.
	t.Setenv("MYSQL_PUBLIC_URL", "")
	t.Setenv("MYSQL_URL", mysqlURL(admin+name))

	path := t.TempDir() + "/sepomex.tsv"
	if err := os.WriteFile(path, []byte("83000\tModelo\tColonia\tHermosillo\tHermosillo\tSonora\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{path}); err != nil {
		t.Fatalf("importación: %v", err)
	}
	// Segunda corrida: la tabla ya tiene datos, no hace nada y no falla.
	if err := run([]string{path}); err != nil {
		t.Fatalf("segunda importación: %v", err)
	}
}

func TestRunArchivoInvalido(t *testing.T) {
	admin := os.Getenv("HOOK_TEST_MYSQL")
	if admin == "" {
		t.Skip("HOOK_TEST_MYSQL no está definida: se salta la prueba con MySQL")
	}
	if err := db.ConnectDSN(admin); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("hook_test_sepomex_%d", time.Now().UnixNano())
	if _, err := db.DB.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.ConnectDSN(admin); err == nil {
			db.DB.Exec("DROP DATABASE IF EXISTS `" + name + "`")
			db.DB.Close()
		}
	})
	db.DB.Close()
	t.Setenv("MYSQL_PUBLIC_URL", "")
	t.Setenv("MYSQL_URL", mysqlURL(admin+name))

	bad := t.TempDir() + "/malo.tsv"
	if err := os.WriteFile(bad, []byte("no es un catálogo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{bad}); err == nil || !strings.Contains(err.Error(), "no se pudo cargar") {
		t.Errorf("archivo inválido: err=%v", err)
	}
}
