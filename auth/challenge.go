package auth

import (
	"net/http"
	"time"

	"github.com/gorilla/sessions"
)

// challengeName — cookie que recuerda, entre la contraseña y el código de 2FA,
// quién está entrando. No es una sesión: LoadUser no la lee.
const challengeName = "hook_2fa"

const (
	// challengeMaxAge — tiempo para escribir el código tras la contraseña.
	challengeMaxAge = 5 * time.Minute
	// enrollMaxAge — tiempo para instalar la app y confirmar el primer código.
	enrollMaxAge = 15 * time.Minute
)

// Challenge — paso pendiente de 2FA. Secret solo existe durante el alta: es el
// secreto nuevo ya cifrado, que se guarda en la base al confirmar el código.
type Challenge struct {
	UserID  string
	Version int64 // users.session_version: si cambia, el paso deja de valer
	Secret  string
}

func (ch Challenge) maxAge() time.Duration {
	if ch.Secret != "" {
		return enrollMaxAge
	}
	return challengeMaxAge
}

// StartChallenge guarda el paso pendiente en su cookie firmada.
func StartChallenge(w http.ResponseWriter, r *http.Request, ch Challenge) error {
	s := newCookie(challengeName)
	s.Options.MaxAge = int(ch.maxAge().Seconds())
	s.Values["user_id"] = ch.UserID
	s.Values["sv"] = ch.Version
	s.Values["secret"] = ch.Secret
	s.Values["started"] = time.Now().Unix()
	return s.Save(r, w)
}

// ReadChallenge lee el paso pendiente; ok es false si no hay o ya caducó.
func ReadChallenge(r *http.Request) (ch Challenge, ok bool) {
	s, err := Store.Get(r, prefixed(challengeName))
	if err != nil {
		return Challenge{}, false
	}
	ch.UserID, _ = s.Values["user_id"].(string)
	ch.Version, _ = s.Values["sv"].(int64)
	ch.Secret, _ = s.Values["secret"].(string)
	started, _ := s.Values["started"].(int64)
	return ch, ch.UserID != "" && time.Since(time.Unix(started, 0)) < ch.maxAge()
}

// ClearChallenge borra la cookie del paso pendiente.
func ClearChallenge(w http.ResponseWriter, r *http.Request) error {
	s := newCookie(challengeName)
	s.Options.MaxAge = -1
	return s.Save(r, w)
}

func newCookie(name string) *sessions.Session {
	s := sessions.NewSession(Store, prefixed(name))
	*s.Options = *Store.Options
	return s
}

// prefixed — en HTTPS la cookie lleva el prefijo __Host-; en HTTP el navegador
// la rechazaría.
func prefixed(name string) string {
	if Store.Options.Secure {
		return hostPrefix + name
	}
	return name
}
