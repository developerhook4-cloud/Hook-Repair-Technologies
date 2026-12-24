package auth

import (
	"crypto/rand"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/sessions"

	"hook-repair/env"
)

// Store es el almacén de sesiones basado en cookies firmadas (mismo esquema
// que Avante). Se inicializa una sola vez con InitStore() en main.go.
var Store *sessions.CookieStore

// SessionName es el nombre de la cookie de sesión (ver cookieName).
const SessionName = "hook_session"

// hostPrefix — con este prefijo el navegador solo acepta la cookie si es Secure,
// de Path=/ y sin Domain: un subdominio no puede plantar una suya.
const hostPrefix = "__Host-"

// minSecretLen — largo mínimo (en bytes) de SESSION_SECRET.
const minSecretLen = 32

const (
	// sessionIdle — sin actividad durante este tiempo, la sesión se cierra.
	sessionIdle = 8 * time.Hour
	// sessionMaxAge — con actividad o sin ella, hay que volver a entrar tras este tiempo.
	sessionMaxAge = 7 * 24 * time.Hour
	// touchEvery — cada cuánto se renueva la cookie de quien sigue activo.
	touchEvery = 5 * time.Minute
)

// InitStore prepara el store de sesiones. La clave de firma sale de
// SESSION_SECRET (mínimo 32 bytes). En producción es OBLIGATORIA: si falta o es
// corta la app no arranca. Fuera de producción, si falta, se genera una clave
// aleatoria (las sesiones se pierden al reiniciar). Nunca hay una clave fija.
func InitStore() {
	secret := os.Getenv("SESSION_SECRET")
	if len(secret) < minSecretLen {
		if env.IsProduction() {
			log.Fatal("SESSION_SECRET es obligatorio en producción y debe medir al menos 32 caracteres. Genera uno con: openssl rand -base64 48")
		}
		key := make([]byte, 48)
		if _, err := rand.Read(key); err != nil {
			log.Fatalf("No se pudo generar una clave de sesión aleatoria: %v", err)
		}
		secret = string(key)
		log.Println("ADVERTENCIA: SESSION_SECRET falta o mide menos de 32 caracteres; se usa una clave aleatoria temporal (las sesiones se pierden al reiniciar). Define SESSION_SECRET antes de desplegar.")
	}

	Store = sessions.NewCookieStore([]byte(secret))
	// El codec de securecookie también caduca (por defecto aceptaba 30 días).
	Store.MaxAge(int(sessionIdle.Seconds()))
	Store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   int(sessionIdle.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   cookieSecure(),
	}
}

// Login guarda en la sesión el id del usuario y su versión de sesiones
// (users.session_version): si luego cambia en la base, la cookie deja de valer.
func Login(w http.ResponseWriter, r *http.Request, userID string, version int64) error {
	now := time.Now()
	return saveSession(w, r, session{userID: userID, version: version, started: now, seen: now})
}

// Touch renueva la cookie de una sesión vigente para que no se cierre por
// inactividad. Conserva la fecha de inicio: la duración máxima no se alarga.
func Touch(w http.ResponseWriter, r *http.Request) error {
	now := time.Now()
	s, ok := readSession(r, now)
	if !ok || now.Sub(s.seen) < touchEvery {
		return nil
	}
	s.seen = now
	return saveSession(w, r, s)
}

// session — lo que guarda la cookie.
type session struct {
	userID        string
	version       int64
	started, seen time.Time
}

func saveSession(w http.ResponseWriter, r *http.Request, data session) error {
	s := newSession()
	s.Values["user_id"] = data.userID
	s.Values["sv"] = data.version
	s.Values["started"] = data.started.Unix()
	s.Values["seen"] = data.seen.Unix()
	return s.Save(r, w)
}

// readSession lee la cookie; ok es false si no hay sesión o ya caducó.
func readSession(r *http.Request, now time.Time) (data session, ok bool) {
	s, err := Store.Get(r, cookieName())
	if err != nil {
		return session{}, false
	}
	userID, _ := s.Values["user_id"].(string)
	version, _ := s.Values["sv"].(int64)
	started, _ := s.Values["started"].(int64) // 0 en cookies de antes de esta regla: caducadas
	seen, _ := s.Values["seen"].(int64)
	data = session{userID: userID, version: version, started: time.Unix(started, 0), seen: time.Unix(seen, 0)}
	return data, userID != "" && now.Sub(data.started) < sessionMaxAge && now.Sub(data.seen) < sessionIdle
}

// Logout borra la sesión (la cookie del navegador). Invalidar las demás
// cookies del usuario es aparte: models.InvalidateSessions.
func Logout(w http.ResponseWriter, r *http.Request) error {
	s := newSession()
	s.Options.MaxAge = -1
	return s.Save(r, w)
}

// cookieName — en HTTPS lleva el prefijo __Host-; en HTTP el navegador la rechazaría.
func cookieName() string {
	if Store.Options.Secure {
		return hostPrefix + SessionName
	}
	return SessionName
}

func newSession() *sessions.Session {
	s := sessions.NewSession(Store, cookieName())
	*s.Options = *Store.Options
	return s
}

// Session devuelve el id y la versión de sesiones guardados en la cookie ("" y 0
// si no hay sesión o ya caducó).
func Session(r *http.Request) (userID string, version int64) {
	s, ok := readSession(r, time.Now())
	if !ok {
		return "", 0
	}
	return s.userID, s.version
}

// cookieSecure — la cookie solo viaja por HTTPS: siempre en producción, y fuera
// de producción cuando COOKIE_SECURE=true.
func cookieSecure() bool {
	return env.IsProduction() || strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true")
}
