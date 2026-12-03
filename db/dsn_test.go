package db

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseMySQLURL(t *testing.T) {
	cases := []struct{ name, raw, want string }{
		{"con puerto", "mysql://u:p@host:3307/mydb", "u:p@tcp(host:3307)/mydb?" + dsnParams},
		{"sin puerto usa 3306", "mysql://u:p@host/mydb", "u:p@tcp(host:3306)/mydb?" + dsnParams},
		{"sin contraseña", "mysql://u@host:1/mydb", "u:@tcp(host:1)/mydb?" + dsnParams},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parseMySQLURL(c.raw); got != c.want {
				t.Errorf("parseMySQLURL(%q) = %q, quiero %q", c.raw, got, c.want)
			}
		})
	}
}

func clearMySQLEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"MYSQL_PUBLIC_URL", "MYSQL_URL", "MYSQLHOST", "MYSQLPORT", "MYSQLUSER", "MYSQLPASSWORD", "MYSQLDATABASE"} {
		t.Setenv(k, "")
	}
}

func TestBuildDSNPrefiereLaURLPublica(t *testing.T) {
	clearMySQLEnv(t)
	t.Setenv("MYSQL_URL", "mysql://a:b@interno:3306/x")
	t.Setenv("MYSQL_PUBLIC_URL", "mysql://c:d@publico:3306/y")
	if got, want := buildDSN(), "c:d@tcp(publico:3306)/y?"+dsnParams; got != want {
		t.Errorf("con ambas URLs: %q, quiero %q", got, want)
	}
	t.Setenv("MYSQL_PUBLIC_URL", "")
	if got, want := buildDSN(), "a:b@tcp(interno:3306)/x?"+dsnParams; got != want {
		t.Errorf("solo MYSQL_URL: %q, quiero %q", got, want)
	}
}

func TestBuildDSNConVariablesSueltas(t *testing.T) {
	clearMySQLEnv(t)
	t.Setenv("MYSQLHOST", "h")
	t.Setenv("MYSQLUSER", "u")
	t.Setenv("MYSQLPASSWORD", "p")
	t.Setenv("MYSQLDATABASE", "d")
	if got, want := buildDSN(), "u:p@tcp(h:3306)/d?"+dsnParams; got != want {
		t.Errorf("sin puerto: %q, quiero %q", got, want)
	}
	t.Setenv("MYSQLPORT", "3399")
	if got, want := buildDSN(), "u:p@tcp(h:3399)/d?"+dsnParams; got != want {
		t.Errorf("con puerto: %q, quiero %q", got, want)
	}
}

func TestConnectDSNFallaSinServidor(t *testing.T) {
	// El puerto 1 no tiene servidor: openPool debe devolver el error del ping.
	if err := ConnectDSN("u:p@tcp(127.0.0.1:1)/x"); err == nil {
		t.Fatal("se esperaba un error al conectar a un puerto cerrado")
	}
}

func TestSeedAdminEmail(t *testing.T) {
	t.Setenv("SEED_ADMIN_EMAIL", "")
	if got := SeedAdminEmail(); got != DefaultSeedAdminEmail {
		t.Errorf("por omisión: %q", got)
	}
	t.Setenv("SEED_ADMIN_EMAIL", "  Root@Taller.COM ")
	if got := SeedAdminEmail(); got != "root@taller.com" {
		t.Errorf("normalizado: %q", got)
	}
}

func TestSplitSQL(t *testing.T) {
	got := splitSQL("-- comentario\nCREATE TABLE a (id INT);\n\n-- otro\nCREATE TABLE b (id INT);\n;")
	if len(got) != 2 || !strings.HasPrefix(got[0], "CREATE TABLE a") || !strings.HasPrefix(got[1], "CREATE TABLE b") {
		t.Errorf("splitSQL = %q", got)
	}
}

// ── Con MySQL (HOOK_TEST_MYSQL) ────────────────────────────────────────

// freshDB crea una base vacía con el esquema listo y deja DB apuntando a ella.
// Devuelve el DSN de esa base. Se borra al terminar la prueba.
func freshDB(t *testing.T) string {
	t.Helper()
	admin := os.Getenv("HOOK_TEST_MYSQL")
	if admin == "" {
		t.Skip("HOOK_TEST_MYSQL no está definida: se salta la prueba con MySQL")
	}
	if err := ConnectDSN(admin); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("hook_test_db_%d", time.Now().UnixNano())
	if _, err := DB.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		DB.Close()
		if err := ConnectDSN(admin); err == nil {
			DB.Exec("DROP DATABASE IF EXISTS `" + name + "`")
			DB.Close()
		}
	})
	DB.Close()
	if err := ConnectDSN(admin + name); err != nil {
		t.Fatal(err)
	}
	EnsureSchema()
	return admin + name
}

func countPostal(t *testing.T) int {
	t.Helper()
	var n int
	if err := DB.QueryRow(`SELECT COUNT(*) FROM postal_codes`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestConnectUsaMYSQL_URL(t *testing.T) {
	dsn := freshDB(t) // "user:pass@tcp(host:port)/hook_test_db_x"
	at := strings.LastIndex(dsn, "@tcp(")
	creds, rest := dsn[:at], dsn[at+len("@tcp("):]
	hostPort, dbname, _ := strings.Cut(rest, ")/")
	clearMySQLEnv(t)
	t.Setenv("MYSQL_URL", "mysql://"+creds+"@"+hostPort+"/"+dbname)
	DB.Close()
	Connect()
	t.Cleanup(func() { DB.Close() })
	if err := DB.Ping(); err != nil {
		t.Fatalf("Connect no dejó una conexión válida: %v", err)
	}
	if got := DB.Stats().MaxOpenConnections; got != 10 {
		t.Errorf("máximo de conexiones = %d, quiero 10", got)
	}
}

func TestLoadPostalFile(t *testing.T) {
	freshDB(t)
	const tsv = "cp\tcolonia\ttipo\tmunicipio\tciudad\testado\n" +
		"06700\tRoma Norte\tColonia\tCuauhtémoc\tCiudad de México\tCiudad de México\n" +
		"83000\tModelo\tColonia\tHermosillo\tHermosillo\tSonora\n"

	// gzip: se detecta por la firma del archivo; el encabezado se omite.
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte(tsv))
	zw.Close()
	n, err := LoadPostalFile(&gz)
	if err != nil || n != 2 || countPostal(t) != 2 {
		t.Fatalf("carga gzip: n=%d err=%v filas=%d", n, err, countPostal(t))
	}
	// Idempotente: con la tabla llena no carga nada.
	if n, err := LoadPostalFile(strings.NewReader(tsv)); err != nil || n != 0 {
		t.Errorf("segunda carga: n=%d err=%v", n, err)
	}
}

func TestLoadPostalFileTextoPlanoYErrores(t *testing.T) {
	freshDB(t)
	if _, err := LoadPostalFile(strings.NewReader("06700\tsolo\tcuatro\tcolumnas\n")); err == nil || !strings.Contains(err.Error(), "línea 1 inválida") {
		t.Errorf("línea corta: err=%v", err)
	}
	if _, err := LoadPostalFile(strings.NewReader("\x1f\x8bno es gzip de verdad")); err == nil || !strings.Contains(err.Error(), "gzip") {
		t.Errorf("gzip corrupto: err=%v", err)
	}
	if countPostal(t) != 0 {
		t.Error("una carga fallida no debe dejar filas (transacción)")
	}
	if n, err := LoadPostalFile(strings.NewReader("83000\tModelo\tColonia\tHermosillo\tHermosillo\tSonora\n")); err != nil || n != 1 {
		t.Errorf("texto plano: n=%d err=%v", n, err)
	}
}

func TestLoadPostalCatalogEnLotes(t *testing.T) {
	freshDB(t)
	var b strings.Builder
	total := postalBatch + 5 // fuerza un flush por lote lleno y otro final
	for i := 0; i < total; i++ {
		fmt.Fprintf(&b, "%05d\tColonia %d\tColonia\tMunicipio\tCiudad\tEstado\n", i%100000, i)
	}
	n, err := LoadPostalCatalog(strings.NewReader(b.String()))
	if err != nil || n != total {
		t.Fatalf("n=%d err=%v, quiero %d", n, err, total)
	}
}

func TestLoadPostalCatalogEsperaElCandado(t *testing.T) {
	freshDB(t)
	ctx := context.Background()
	conn, err := DB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var locked int
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(?, 0)`, postalLock).Scan(&locked); err != nil || locked != 1 {
		t.Fatalf("bloquear el catálogo: locked=%d err=%v", locked, err)
	}
	released := false
	release := func() {
		if !released {
			if _, err := conn.ExecContext(ctx, `SELECT RELEASE_LOCK(?)`, postalLock); err != nil {
				t.Error(err)
			}
			released = true
		}
	}
	defer release()

	done := make(chan error, 1)
	go func() {
		n, err := LoadPostalCatalog(strings.NewReader("83000\tModelo\tColonia\tHermosillo\tHermosillo\tSonora\n"))
		if err == nil && n != 1 {
			err = fmt.Errorf("cargó %d filas, quiero 1", n)
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("la carga terminó mientras otro proceso tenía el candado: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la carga no continuó al liberar el candado")
	}
}

func TestEnsurePostalCatalog(t *testing.T) {
	freshDB(t)
	// Archivo inexistente y archivo ilegible: solo registran, no fallan.
	t.Setenv("SEPOMEX_FILE", t.TempDir()+"/no-existe.tsv")
	EnsurePostalCatalog()
	t.Setenv("SEPOMEX_FILE", t.TempDir()) // un directorio no se puede leer como archivo
	EnsurePostalCatalog()
	if countPostal(t) != 0 {
		t.Fatal("no debía cargar nada")
	}
	path := t.TempDir() + "/cat.tsv"
	if err := os.WriteFile(path, []byte("83000\tModelo\tColonia\tHermosillo\tHermosillo\tSonora\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEPOMEX_FILE", path)
	EnsurePostalCatalog()
	if countPostal(t) != 1 {
		t.Errorf("filas = %d, quiero 1", countPostal(t))
	}
	t.Setenv("SEPOMEX_FILE", "")
	EnsurePostalCatalog() // ruta por omisión: no existe en el repo, solo registra
}
