package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hook-repair/auth"
	"hook-repair/db"
	"hook-repair/models"
)

// Verificación en dos pasos: sin el segundo paso no hay sesión, y cada código
// sirve una sola vez.

// browser guarda las cookies entre peticiones, como un navegador con su propia IP.
type browser struct {
	app     *testApp
	ip      string
	cookies map[string]*http.Cookie
	// enrollCode — el código que gastó confirm.
	enrollCode string
}

func newBrowser(a *testApp) *browser {
	uniqMu.Lock()
	defer uniqMu.Unlock()
	uniq++
	return &browser{app: a, ip: fmt.Sprintf("10.44.%d.%d", uniq/250, uniq%250+1), cookies: map[string]*http.Cookie{}}
}

func (b *browser) do(method, path string, body any) resp {
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = b.ip + ":40000"
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	b.app.router.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
		}
	}
	return resp{Code: rec.Code, Body: rec.Body.Bytes(), Hdr: rec.Header()}
}

// password hace el primer paso y devuelve el que falta ("" si ya entró).
func (b *browser) password(t *testing.T, email string) string {
	t.Helper()
	r := b.do("POST", "/api/auth/login", map[string]string{"email": email, "password": testPassword})
	expect(t, "contraseña de "+email, r, http.StatusOK)
	var out struct{ TwoFactor string }
	r.decode(t, &out)
	return out.TwoFactor
}

func (b *browser) verify(code string) resp {
	return b.do("POST", "/api/auth/2fa/verify", map[string]string{"code": code})
}

func (b *browser) signedIn() bool { return b.do("GET", "/api/auth/me", nil).Code == http.StatusOK }

// enroll hace el alta desde el login y devuelve el secreto y los códigos de respaldo.
func (b *browser) enroll(t *testing.T, email string) (secret string, backup []string) {
	t.Helper()
	if step := b.password(t, email); step != "setup" {
		t.Fatalf("paso = %q, quiero setup", step)
	}
	secret = b.setup(t, nil)
	return secret, b.confirm(t, secret)
}

func (b *browser) setup(t *testing.T, identity any) string {
	t.Helper()
	r := b.do("POST", "/api/auth/2fa/setup", identity)
	expect(t, "setup", r, http.StatusOK)
	var out struct{ Secret, QR string }
	r.decode(t, &out)
	if !strings.HasPrefix(out.QR, "data:image/png;base64,") {
		t.Errorf("qr = %.40s", out.QR)
	}
	return out.Secret
}

func (b *browser) confirm(t *testing.T, secret string) []string {
	t.Helper()
	b.enrollCode = totp(t, secret, 0)
	r := b.do("POST", "/api/auth/2fa/confirm", map[string]string{"code": b.enrollCode})
	expect(t, "confirm", r, http.StatusOK)
	var out struct{ BackupCodes []string }
	r.decode(t, &out)
	return out.BackupCodes
}

// totp calcula el código de la app para el periodo actual más `offset`.
func totp(t *testing.T, secret string, offset int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, time.Now().Unix()/30+offset)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1_000_000)
}

// wrongTotp — un código que no es de ninguno de los periodos cercanos.
func wrongTotp(t *testing.T, secret string) string {
	t.Helper()
	for n := 0; ; n++ {
		code, valid := fmt.Sprintf("%06d", n), false
		for offset := int64(-2); offset <= 2; offset++ {
			valid = valid || code == totp(t, secret, offset)
		}
		if !valid {
			return code
		}
	}
}

// forgetUsedCode permite usar otro código sin esperar 30 s.
func forgetUsedCode(t *testing.T, email string) {
	t.Helper()
	if _, err := db.DB.Exec(`UPDATE users SET totp_last_step = 0 WHERE email = ?`, email); err != nil {
		t.Fatal(err)
	}
}

// twoFactorShop — un taller con la verificación en dos pasos encendida.
func twoFactorShop(t *testing.T) *shop {
	t.Helper()
	s := newShop(t)
	t.Cleanup(models.InitTwoFactor) // corre después de que Setenv quite la clave
	t.Setenv("TOTP_ENC_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32)))
	models.InitTwoFactor()
	return s
}

func TestAdminDebeConfigurarLosDosPasosParaEntrar(t *testing.T) {
	s := twoFactorShop(t)
	if r := s.app.do(s.Admin, "GET", s.path("/users"), nil); r.Code != http.StatusUnauthorized {
		t.Errorf("la sesión anterior de un administrador sin 2FA debe cerrarse: %s", r)
	}

	b := newBrowser(s.app)
	if step := b.password(t, s.Email); step != "setup" {
		t.Fatalf("paso = %q, quiero setup", step)
	}
	if b.cookies[auth.SessionName] != nil || b.signedIn() {
		t.Fatal("la contraseña sola abrió sesión")
	}
	expect(t, "verify sin alta", b.verify("123456"), http.StatusBadRequest)
	expect(t, "confirm sin setup", b.do("POST", "/api/auth/2fa/confirm", map[string]string{"code": "123456"}), http.StatusBadRequest)
	secret := b.setup(t, nil)
	expect(t, "confirm con código malo", b.do("POST", "/api/auth/2fa/confirm", map[string]string{"code": wrongTotp(t, secret)}), http.StatusBadRequest)
	if b.signedIn() {
		t.Fatal("un código incorrecto abrió sesión")
	}
	codes := b.confirm(t, secret)
	if len(codes) != 10 || !b.signedIn() {
		t.Fatalf("tras el alta quiero sesión y 10 códigos, hay %d", len(codes))
	}

	var stored string
	if err := db.DB.QueryRow(`SELECT totp_secret FROM users WHERE email = ?`, s.Email).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "" || strings.Contains(stored, secret) {
		t.Errorf("el secreto se guardó sin cifrar: %q", stored)
	}
}

func TestLoginConCodigoDeUnSoloUso(t *testing.T) {
	s := twoFactorShop(t)
	first := newBrowser(s.app)
	secret, _ := first.enroll(t, s.Email)

	b := newBrowser(s.app)
	if step := b.password(t, s.Email); step != "code" {
		t.Fatalf("paso = %q, quiero code", step)
	}
	expect(t, "setup con 2FA activa y sin código", b.do("POST", "/api/auth/2fa/setup", nil), http.StatusForbidden)
	expect(t, "código ya usado en el alta", b.verify(first.enrollCode), http.StatusBadRequest)
	next := totp(t, secret, 1)
	expect(t, "código siguiente", b.verify(next), http.StatusOK)
	if !b.signedIn() {
		t.Fatal("el código correcto no abrió sesión")
	}

	other := newBrowser(s.app)
	other.password(t, s.Email)
	expect(t, "el mismo código otra vez", other.verify(next), http.StatusBadRequest)
	expect(t, "sin contraseña", newBrowser(s.app).verify(next), http.StatusUnauthorized)
}

func TestElMismoCodigoALaVezEntraUnaSolaVez(t *testing.T) {
	s := twoFactorShop(t)
	secret, backup := newBrowser(s.app).enroll(t, s.Email)
	for name, code := range map[string]string{"app": totp(t, secret, 1), "respaldo": backup[0]} {
		const tries = 4 // menos que el tope de intentos de la cuenta
		browsers := make([]*browser, tries)
		for i := range browsers {
			browsers[i] = newBrowser(s.app)
			browsers[i].password(t, s.Email)
		}
		var wg sync.WaitGroup
		results := make([]int, tries)
		for i, b := range browsers {
			wg.Go(func() { results[i] = b.verify(code).Code })
		}
		wg.Wait()
		entered := 0
		for _, status := range results {
			if status == http.StatusOK {
				entered++
			}
		}
		if entered != 1 {
			t.Errorf("%s: entraron %d, quiero 1 (%v)", name, entered, results)
		}
	}
}

func TestCodigoDeRespaldo(t *testing.T) {
	s := twoFactorShop(t)
	_, backup := newBrowser(s.app).enroll(t, s.Email)

	b := newBrowser(s.app)
	b.password(t, s.Email)
	expect(t, "respaldo en minúsculas", b.verify(strings.ToLower(backup[3])), http.StatusOK)
	again := newBrowser(s.app)
	again.password(t, s.Email)
	expect(t, "respaldo ya usado", again.verify(backup[3]), http.StatusBadRequest)

	r := b.do("POST", "/api/users/me/2fa/backup-codes", map[string]string{"password": testPassword, "code": backup[4]})
	expect(t, "códigos nuevos", r, http.StatusOK)
	expect(t, "respaldo reemplazado", again.verify(backup[5]), http.StatusBadRequest)
	var fresh struct{ BackupCodes []string }
	r.decode(t, &fresh)
	expect(t, "respaldo nuevo", again.verify(fresh.BackupCodes[0]), http.StatusOK)
}

func TestLimiteDeCodigosNoSeLimpiaConLaContrasena(t *testing.T) {
	s := twoFactorShop(t)
	secret, _ := newBrowser(s.app).enroll(t, s.Email)
	b := newBrowser(s.app)
	for i := range 5 {
		b.password(t, s.Email)
		expect(t, fmt.Sprintf("código malo %d", i+1), b.verify(wrongTotp(t, secret)), http.StatusBadRequest)
	}
	b.password(t, s.Email)
	expect(t, "código bueno tras 5 malos", b.verify(totp(t, secret, 1)), http.StatusTooManyRequests)

	// Rotar la IP da 5 más en total, no 5 por cada IP.
	last := newBrowser(s.app)
	for range 5 {
		last.password(t, s.Email)
		last.verify(wrongTotp(t, secret))
	}
	last = newBrowser(s.app)
	last.password(t, s.Email)
	expect(t, "otra IP tras 10 malos", last.verify(totp(t, secret, 1)), http.StatusTooManyRequests)
}

func TestElPasoPendienteCaeSiCambiaLaCuenta(t *testing.T) {
	s := twoFactorShop(t)
	owner := newBrowser(s.app)
	secret, _ := owner.enroll(t, s.Email)
	pending := newBrowser(s.app)
	pending.password(t, s.Email)
	expect(t, "cerrar sesión", owner.do("POST", "/api/auth/logout", nil), http.StatusNoContent)
	expect(t, "código con el paso anterior", pending.verify(totp(t, secret, 1)), http.StatusUnauthorized)
}

func TestDosPasosOpcionalDesdePerfil(t *testing.T) {
	s := twoFactorShop(t)
	admin := newBrowser(s.app)
	admin.enroll(t, s.Email)
	email := "cajero" + unique() + "@ejemplo.com"
	expect(t, "crear cajero", admin.do("POST", s.path("/users"), map[string]any{
		"name": "Cajero Uno", "email": email, "password": testPassword, "roleId": s.roles["Cajero"].ID,
	}), http.StatusCreated)

	b, other := newBrowser(s.app), newBrowser(s.app)
	if step := b.password(t, email); step != "" || !b.signedIn() {
		t.Fatalf("a un cajero sin 2FA no se le pide: paso %q", step)
	}
	other.password(t, email)
	identity := map[string]string{"password": testPassword}
	expect(t, "setup sin contraseña", b.do("POST", "/api/auth/2fa/setup", map[string]string{"password": "otra"}), http.StatusBadRequest)
	expect(t, "desactivar sin tenerla", b.do("POST", "/api/users/me/2fa/disable", identity), http.StatusBadRequest)
	expect(t, "respaldo sin tenerla", b.do("POST", "/api/users/me/2fa/backup-codes", identity), http.StatusBadRequest)
	secret := b.setup(t, identity)
	b.confirm(t, secret)
	if !b.signedIn() || other.signedIn() {
		t.Error("activarla debe conservar esta sesión y cerrar las demás")
	}

	expect(t, "desactivar solo con la contraseña", b.do("POST", "/api/users/me/2fa/disable", identity), http.StatusBadRequest)
	identity["code"] = totp(t, secret, 1)
	expect(t, "desactivar", b.do("POST", "/api/users/me/2fa/disable", identity), http.StatusOK)
	if step := newBrowser(s.app).password(t, email); step != "" || !b.signedIn() {
		t.Errorf("desactivada no debe pedir código (paso %q) ni cerrar esta sesión", step)
	}
}

func TestObligatoriaNoSeDesactivaYSePuedeCambiarDeTelefono(t *testing.T) {
	s := twoFactorShop(t)
	b := newBrowser(s.app)
	secret, _ := b.enroll(t, s.Email)
	expect(t, "desactivar", b.do("POST", "/api/users/me/2fa/disable",
		map[string]string{"password": testPassword, "code": totp(t, secret, 1)}), http.StatusForbidden)
	forgetUsedCode(t, s.Email)
	renewed := b.setup(t, map[string]string{"password": testPassword, "code": totp(t, secret, 0)})
	b.confirm(t, renewed)

	again := newBrowser(s.app)
	again.password(t, s.Email)
	expect(t, "teléfono anterior", again.verify(totp(t, secret, 1)), http.StatusBadRequest)
	expect(t, "teléfono nuevo", again.verify(totp(t, renewed, 1)), http.StatusOK)
}

func TestUsuarioAscendidoDebeConfigurarla(t *testing.T) {
	s := twoFactorShop(t)
	admin := newBrowser(s.app)
	admin.enroll(t, s.Email)
	email := "ascenso" + unique() + "@ejemplo.com"
	r := admin.do("POST", s.path("/users"), map[string]any{"name": "Ana Uno", "email": email, "password": testPassword, "roleId": s.roles["Cajero"].ID})
	expect(t, "crear", r, http.StatusCreated)
	var created struct{ ID string }
	r.decode(t, &created)
	b := newBrowser(s.app)
	b.password(t, email)
	expect(t, "ascender", admin.do("PUT", s.path("/users/"+created.ID),
		map[string]any{"name": "Ana Uno", "email": email, "roleId": s.roles["Administrador"].ID}), http.StatusOK)
	if b.signedIn() {
		t.Error("un administrador sin 2FA conservó su sesión")
	}
	if step := b.password(t, email); step != "setup" {
		t.Errorf("paso = %q, quiero setup", step)
	}
}

func TestRestablecerLosDosPasosDeOtro(t *testing.T) {
	s := twoFactorShop(t)
	admin := newBrowser(s.app)
	admin.enroll(t, s.Email)
	email := "socio" + unique() + "@ejemplo.com"
	r := admin.do("POST", s.path("/users"), map[string]any{"name": "Socio Uno", "email": email, "password": testPassword, "roleId": s.roles["Administrador"].ID})
	expect(t, "crear", r, http.StatusCreated)
	var created struct{ ID string }
	r.decode(t, &created)
	partner := newBrowser(s.app)
	partner.enroll(t, email)

	var me struct{ User models.SessionUser }
	admin.do("GET", "/api/auth/me", nil).decode(t, &me)
	expect(t, "a uno mismo", admin.do("DELETE", s.path("/users/"+me.User.ID+"/2fa"), nil), http.StatusBadRequest)
	expect(t, "id inválido", admin.do("DELETE", s.path("/users/x/2fa"), nil), http.StatusNotFound)
	expect(t, "restablecer", admin.do("DELETE", s.path("/users/"+created.ID+"/2fa"), nil), http.StatusOK)
	if partner.signedIn() {
		t.Error("restablecer debe cerrar las sesiones")
	}
	if step := partner.password(t, email); step != "setup" {
		t.Errorf("paso = %q, quiero setup", step)
	}
	expect(t, "restablecer desde otro taller", admin.do("DELETE", "/api/organizations/"+s.OrgID+"/users/"+created.ID+"/2fa", nil), http.StatusForbidden)

	actions := map[string]bool{}
	var page models.Page[models.AuditEntry]
	admin.do("GET", s.path("/audit?pageSize=200"), nil).decode(t, &page)
	for _, e := range page.Items {
		if e.EntityID == created.ID {
			actions[e.Action] = true
		}
	}
	for _, want := range []string{models.AuditTwoFactorOn, models.AuditTwoFactorReset, models.AuditLogin} {
		if !actions[want] {
			t.Errorf("falta %s en la bitácora: %v", want, actions)
		}
	}
}

func TestPlataformaRestableceAUnTaller(t *testing.T) {
	s := twoFactorShop(t)
	newBrowser(s.app).enroll(t, s.Email)
	var userID string
	if err := db.DB.QueryRow(`SELECT id FROM users WHERE email = ?`, s.Email).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	platform := newBrowser(s.app)
	t.Cleanup(func() { // la cuenta raíz la comparten las demás pruebas
		if err := models.ResetTwoFactorByEmail(seedAdminEmail); err != nil {
			t.Error(err)
		}
	})
	r := platform.do("POST", "/api/auth/login", map[string]string{"email": seedAdminEmail, "password": seedAdminPassword})
	if !strings.Contains(string(r.Body), `"setup"`) {
		t.Fatalf("la plataforma también debe configurarla: %s", r)
	}
	platform.confirm(t, platform.setup(t, nil))
	path := "/api/organizations/" + s.OrgID + "/users/"
	expect(t, "id inválido", platform.do("DELETE", path+"x/2fa", nil), http.StatusNotFound)
	expect(t, "restablecer", platform.do("DELETE", path+userID+"/2fa", nil), http.StatusOK)
	if step := newBrowser(s.app).password(t, s.Email); step != "setup" {
		t.Errorf("paso = %q, quiero setup", step)
	}
	if err := models.ResetTwoFactorByEmail("nadie@ejemplo.com"); err != models.ErrNotFound {
		t.Errorf("correo desconocido: %v", err)
	}
}

func TestEntrarComoOtroCierraLaSesionAbierta(t *testing.T) {
	s := twoFactorShop(t)
	admin := newBrowser(s.app)
	admin.enroll(t, s.Email)
	email := "turno" + unique() + "@ejemplo.com"
	expect(t, "crear", admin.do("POST", s.path("/users"), map[string]any{
		"name": "Turno Uno", "email": email, "password": testPassword, "roleId": s.roles["Cajero"].ID,
	}), http.StatusCreated)
	b := newBrowser(s.app)
	b.password(t, email)
	if step := b.password(t, s.Email); step != "code" || b.signedIn() {
		t.Errorf("paso %q: la sesión del cajero debía cerrarse", step)
	}
}

func TestSinClaveUnaCuentaConDosPasosNoEntra(t *testing.T) {
	s := twoFactorShop(t)
	secret, _ := newBrowser(s.app).enroll(t, s.Email)
	t.Setenv("TOTP_ENC_KEY", "")
	models.InitTwoFactor()
	b := newBrowser(s.app)
	if step := b.password(t, s.Email); step != "code" {
		t.Fatalf("paso = %q, quiero code", step)
	}
	expect(t, "código sin clave en el servidor", b.verify(totp(t, secret, 1)), http.StatusConflict)
}
