// Package env — datos del entorno de ejecución compartidos por varios paquetes.
package env

import (
	"os"
	"strings"
)

// Name devuelve el nombre del entorno configurado para la aplicación.
func Name() string {
	for _, key := range []string{"RAILWAY_ENVIRONMENT_NAME", "RAILWAY_ENVIRONMENT", "APP_ENV"} {
		if name := strings.TrimSpace(os.Getenv(key)); name != "" {
			return name
		}
	}
	return "local"
}

// IsProduction dice si la app corre en producción: Railway pone
// RAILWAY_ENVIRONMENT_NAME / RAILWAY_ENVIRONMENT, y APP_ENV=production lo
// permite marcar a mano en cualquier otro servidor.
func IsProduction() bool {
	return os.Getenv("RAILWAY_ENVIRONMENT_NAME") != "" ||
		os.Getenv("RAILWAY_ENVIRONMENT") != "" ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production")
}
