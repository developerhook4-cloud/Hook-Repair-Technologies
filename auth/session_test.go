package auth

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/gorilla/sessions"
)

// clearEnv deja el entorno como una máquina local sin configuración.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"SESSION_SECRET", "RAILWAY_ENVIRONMENT_NAME", "RAILWAY_ENVIRONMENT", "APP_ENV"} {
		t.Setenv(k, "")
	}
}

// Sin SESSION_SECRET (fuera de producción) NO se puede volver a usar la clave
// fija que estaba en el código: una cookie firmada con ella debe ser rechazada.
func TestInitStoreSinSecretNoUsaClaveFija(t *testing.T) {
	clearEnv(t)
	old := sessions.NewCookieStore([]byte("cambia-esto-por-una-clave-larga-y-aleatoria-en-produccion"))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	s, _ := old.Get(req, SessionName)
	s.Values["user_id"] = "1"
	if err := s.Save(req, rec); err != nil {
		t.Fatal(err)
	}

	InitStore()
	forged := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		forged.AddCookie(c)
	}
	if id, _ := Session(forged); id != "" {
		t.Fatalf("la cookie firmada con la clave fija fue aceptada (user_id=%q)", id)
	}
}

// Una sesión creada con la clave aleatoria sí funciona de ida y vuelta.
func TestInitStoreSinSecretFuncionaYCaducaA8Horas(t *testing.T) {
	clearEnv(t)
	InitStore()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if err := Login(rec, req, "42", 7); err != nil {
		t.Fatal(err)
	}
	back := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		back.AddCookie(c)
		if c.MaxAge != 8*60*60 {
			t.Errorf("MaxAge de la cookie = %d, quiero %d", c.MaxAge, 8*60*60)
		}
	}
	if id, v := Session(back); id != "42" || v != 7 {
		t.Fatalf("sesión = (%q, %d), quiero (42, 7)", id, v)
	}
}

// Cada arranque sin SESSION_SECRET genera una clave distinta.
func TestInitStoreClaveAleatoriaDistintaCadaVez(t *testing.T) {
	clearEnv(t)
	login := func() *http.Cookie {
		InitStore()
		rec := httptest.NewRecorder()
		if err := Login(rec, httptest.NewRequest(http.MethodGet, "/", nil), "1", 0); err != nil {
			t.Fatal(err)
		}
		return rec.Result().Cookies()[0]
	}
	c := login()
	InitStore() // otra clave
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	if id, _ := Session(req); id != "" {
		t.Fatal("dos InitStore seguidos generaron la misma clave")
	}
}

// En producción, un SESSION_SECRET ausente o corto detiene el arranque.
func TestInitStoreProduccionSinSecretTermina(t *testing.T) {
	if os.Getenv("HOOK_TEST_FATAL") == "1" {
		InitStore()
		return
	}
	for _, secret := range []string{"", "muy-corto"} {
		cmd := exec.Command(os.Args[0], "-test.run=TestInitStoreProduccionSinSecretTermina")
		cmd.Env = append(os.Environ(), "HOOK_TEST_FATAL=1", "APP_ENV=production", "SESSION_SECRET="+secret)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("SESSION_SECRET=%q en producción debía terminar con error; salida: %s", secret, out)
		}
	}
}

// Con un secret válido en producción arranca normal.
func TestInitStoreProduccionConSecretValido(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	InitStore()
	if Store == nil {
		t.Fatal("Store nulo")
	}
}

// La cookie es Secure en producción aunque COOKIE_SECURE no esté definida, y
// fuera de producción solo con COOKIE_SECURE=true.
func TestCookieSecure(t *testing.T) {
	cases := []struct {
		name         string
		appEnv, flag string
		want         bool
	}{
		{"local sin flag", "", "", false},
		{"local con COOKIE_SECURE=true", "", "true", true},
		{"produccion sin flag", "production", "", true},
		{"produccion con COOKIE_SECURE=false", "production", "false", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("COOKIE_SECURE", tc.flag)
			t.Setenv("SESSION_SECRET", "0123456789abcdef0123456789abcdef")
			InitStore()
			if Store.Options.Secure != tc.want {
				t.Fatalf("Secure = %v, quiero %v", Store.Options.Secure, tc.want)
			}
			rec := httptest.NewRecorder()
			if err := Login(rec, httptest.NewRequest(http.MethodGet, "/", nil), "1", 0); err != nil {
				t.Fatal(err)
			}
			if got := rec.Result().Cookies()[0].Secure; got != tc.want {
				t.Fatalf("cookie Secure = %v, quiero %v", got, tc.want)
			}
		})
	}
}

// requestWith guarda esa sesión y devuelve una petición que trae su cookie.
func requestWith(t *testing.T, data session) *http.Request {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if err := saveSession(rec, req, data); err != nil {
		t.Fatal(err)
	}
	back := httptest.NewRequest(http.MethodGet, "/", nil)
	back.AddCookie(rec.Result().Cookies()[0])
	return back
}

func TestSessionCaduca(t *testing.T) {
	clearEnv(t)
	InitStore()
	now := time.Now()
	for _, tc := range []struct {
		name          string
		started, seen time.Time
		valid         bool
	}{
		{"recién usada", now.Add(-time.Hour), now, true},
		{"casi 8 horas sin uso", now.Add(-24 * time.Hour), now.Add(-8*time.Hour + time.Minute), true},
		{"8 horas sin uso", now.Add(-24 * time.Hour), now.Add(-8 * time.Hour), false},
		{"7 días aunque siga en uso", now.Add(-7 * 24 * time.Hour), now, false},
		{"cookie anterior a esta regla", time.Unix(0, 0), time.Unix(0, 0), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, _ := Session(requestWith(t, session{userID: "9", version: 3, started: tc.started, seen: tc.seen}))
			if (id == "9") != tc.valid {
				t.Fatalf("id = %q, quiero sesión válida = %v", id, tc.valid)
			}
		})
	}
}

func TestTouchRenuevaSinAlargarLaDuracionMaxima(t *testing.T) {
	clearEnv(t)
	InitStore()
	now := time.Now()
	started := now.Add(-48 * time.Hour)

	rec := httptest.NewRecorder()
	if err := Touch(rec, requestWith(t, session{userID: "9", version: 3, started: started, seen: now.Add(-time.Minute)})); err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Result().Cookies()); n != 0 {
		t.Errorf("con actividad reciente no se reemite la cookie, llegaron %d", n)
	}

	rec = httptest.NewRecorder()
	if err := Touch(rec, requestWith(t, session{userID: "9", version: 3, started: started, seen: now.Add(-time.Hour)})); err != nil {
		t.Fatal(err)
	}
	back := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range rec.Result().Cookies() {
		back.AddCookie(c)
	}
	s, ok := readSession(back, now)
	if !ok || s.version != 3 || s.started.Unix() != started.Unix() || now.Sub(s.seen) > time.Minute {
		t.Fatalf("sesión renovada = %+v (vigente %v)", s, ok)
	}

	rec = httptest.NewRecorder()
	if err := Touch(rec, requestWith(t, session{userID: "9", started: started, seen: now.Add(-9 * time.Hour)})); err != nil {
		t.Fatal(err)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("una sesión caducada no debe renovarse")
	}
}

func TestCookieConPrefijoHostEnHTTPS(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	InitStore()
	rec := httptest.NewRecorder()
	if err := Login(rec, httptest.NewRequest(http.MethodGet, "/", nil), "1", 0); err != nil {
		t.Fatal(err)
	}
	c := rec.Result().Cookies()[0]
	if c.Name != "__Host-hook_session" || !c.Secure || c.Path != "/" || c.Domain != "" {
		t.Fatalf("la cookie no cumple __Host-: %+v", c)
	}
}
