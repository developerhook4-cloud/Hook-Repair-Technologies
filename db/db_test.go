package db

import (
	"os"
	"testing"
	"time"
)

// TestPoolAfterIdle se ejecuta bajo demanda. Solo abre conexiones y consulta
// su identificador, por lo que puede apuntar a una instancia de Railway.
func TestPoolAfterIdle(t *testing.T) {
	dsn := os.Getenv("HOOK_TEST_POOL_IDLE_DSN")
	if dsn == "" {
		t.Skip("configura HOOK_TEST_POOL_IDLE_DSN para verificar el pool tras un periodo sin tráfico")
	}
	wait := 10 * time.Minute
	if value := os.Getenv("HOOK_TEST_POOL_IDLE_WAIT"); value != "" {
		var err error
		wait, err = time.ParseDuration(value)
		if err != nil || wait <= 2*time.Minute {
			t.Fatal("HOOK_TEST_POOL_IDLE_WAIT debe indicar una duración mayor a 2 minutos")
		}
	}

	if err := ConnectDSN(dsn); err != nil {
		t.Fatal("no se pudo abrir el pool de la prueba")
	}
	t.Cleanup(func() { DB.Close() })
	if got := DB.Stats().MaxOpenConnections; got != 10 {
		t.Errorf("máximo de conexiones abiertas = %d, se esperaba 10", got)
	}
	readConnection := func() uint64 {
		t.Helper()
		var id uint64
		if err := DB.QueryRow(`SELECT CONNECTION_ID()`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	first := readConnection()
	done := time.After(wait)
	t.Logf("pool sin tráfico durante %s", wait)
	<-done
	if closed := DB.Stats().MaxIdleTimeClosed; closed == 0 {
		t.Error("el pool debía retirar la conexión ociosa antes de la siguiente consulta")
	}
	if next := readConnection(); next == first {
		t.Error("el pool debía usar una conexión nueva")
	}
}
