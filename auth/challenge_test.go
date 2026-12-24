package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// challengeRequest guarda un paso pendiente emitido hace `age` y devuelve la
// petición que lo trae de vuelta.
func challengeRequest(t *testing.T, ch Challenge, age time.Duration) *http.Request {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	s := newCookie(challengeName)
	s.Values["user_id"], s.Values["sv"], s.Values["secret"] = ch.UserID, ch.Version, ch.Secret
	s.Values["started"] = time.Now().Add(-age).Unix()
	if err := s.Save(req, rec); err != nil {
		t.Fatal(err)
	}
	back := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		back.AddCookie(c)
	}
	return back
}

func TestPasoPendienteCaduca(t *testing.T) {
	clearEnv(t)
	InitStore()
	code := Challenge{UserID: "7", Version: 3}
	setup := Challenge{UserID: "7", Version: 3, Secret: "cifrado"}
	for _, tc := range []struct {
		name string
		ch   Challenge
		age  time.Duration
		want bool
	}{
		{"código a los 4 min", code, 4 * time.Minute, true},
		{"código a los 6 min", code, 6 * time.Minute, false},
		{"alta a los 14 min", setup, 14 * time.Minute, true},
		{"alta a los 16 min", setup, 16 * time.Minute, false},
		{"sin usuario", Challenge{}, 0, false},
	} {
		got, ok := ReadChallenge(challengeRequest(t, tc.ch, tc.age))
		if ok != tc.want || (ok && got != tc.ch) {
			t.Errorf("%s: %+v ok=%v, quiero %v", tc.name, got, ok, tc.want)
		}
	}
}

func TestPasoPendienteNoEsUnaSesion(t *testing.T) {
	clearEnv(t)
	InitStore()
	rec := httptest.NewRecorder()
	if err := StartChallenge(rec, httptest.NewRequest(http.MethodGet, "/", nil), Challenge{UserID: "7", Version: 3}); err != nil {
		t.Fatal(err)
	}
	c := rec.Result().Cookies()[0]
	if !c.HttpOnly || c.MaxAge != 300 || c.Name != "hook_2fa" {
		t.Errorf("cookie = %+v", c)
	}
	// Renombrada como cookie de sesión tampoco vale: la firma incluye el nombre.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: SessionName, Value: c.Value})
	if id, _ := Session(req); id != "" {
		t.Errorf("el paso pendiente abrió sesión de %s", id)
	}
}

func TestPasoPendienteEnProduccionUsaPrefijoHost(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	InitStore()
	rec := httptest.NewRecorder()
	if err := StartChallenge(rec, httptest.NewRequest(http.MethodGet, "/", nil), Challenge{UserID: "7"}); err != nil {
		t.Fatal(err)
	}
	if c := rec.Result().Cookies()[0]; c.Name != "__Host-hook_2fa" || !c.Secure || c.Path != "/" {
		t.Errorf("cookie = %+v", c)
	}
}
