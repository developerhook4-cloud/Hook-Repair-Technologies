package handlers

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"hook-repair/auth"
	"hook-repair/models"
)

// ── Límite de intentos de login ────────────────────────────────────────
// Solo cuentan los intentos fallidos. Cada intento se anota ANTES de comprobar la
// contraseña (reserveLogin) y se retira si no falló: así muchas peticiones a la
// vez no pasan todas mientras bcrypt trabaja. Hay tres contadores independientes:
//   - por par email+IP: 5 fallos cada 15 minutos (frena el adivinar la
//     contraseña de una cuenta desde un mismo origen). Es por par para que un
//     atacante no pueda bloquear a la víctima real fallando a propósito su
//     correo desde otra IP (KAN-155);
//   - por email, global: 50 fallos cada 15 minutos sumando todas las IP (tope
//     contra ataques distribuidos que usan muchas IP para un mismo correo);
//   - por IP: 20 fallos cada 15 minutos (más holgado para no bloquear a una
//     oficina entera que comparte salida a internet).
//
// Un login correcto solo limpia el contador de SU par email+IP, nunca el de la
// IP ni el global: si no, alternar fallos con un login propio daría intentos
// ilimitados. La IP es c.ClientIP(): solo es fiable si TRUSTED_PROXIES describe
// bien al proxy (ver TrustedProxies).
// El bloqueo por email responde igual exista o no la cuenta (no revela cuáles
// correos están registrados). Los contadores viven en memoria (se pierden al
// reiniciar) y las entradas vencidas se barren para que los mapas no crezcan.

const (
	loginMaxFailsEmail       = 5
	loginMaxFailsEmailGlobal = 50
	loginMaxFailsIP          = 20
	codeMaxFailsUser         = 10
	loginWindow              = 15 * time.Minute
	// loginMaxKeys — tope de claves por mapa; lleno (tras barrer lo vencido) ya
	// no se siguen claves nuevas, así un barrido de correos inventados no agota
	// la memoria.
	loginMaxKeys = 10000
	// loginSweepEvery — cada cuánto se barren las entradas vencidas.
	loginSweepEvery = time.Minute
)

var loginLimiter = struct {
	sync.Mutex
	// byEmail — fallos globales por email (todas las IP); byEmailIP — por
	// "email|ip".
	byIP, byEmail, byEmailIP map[string][]time.Time
	lastSweep                time.Time
}{byIP: map[string][]time.Time{}, byEmail: map[string][]time.Time{}, byEmailIP: map[string][]time.Time{}}

// emailIPKey — clave del contador por par email+IP.
func emailIPKey(email, ip string) string { return email + "|" + ip }

// normalizeLoginEmail deja el correo como se guarda. Uno más largo que la columna
// no puede existir: cuenta como vacío, para no guardarlo como clave del límite.
func normalizeLoginEmail(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if utf8.RuneCountInString(email) > models.MaxEmailLen {
		return ""
	}
	return email
}

// recentFails deja en m[key] solo los fallos dentro de la ventana (y borra la
// clave si quedó vacía) y devuelve cuántos son. Pide el candado tomado.
func recentFails(m map[string][]time.Time, key string, now time.Time) int {
	old, ok := m[key]
	if !ok {
		return 0
	}
	recent := old[:0]
	for _, t := range old {
		if now.Sub(t) < loginWindow {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(m, key)
		return 0
	}
	m[key] = recent
	return len(recent)
}

// sweepLogin barre todas las claves vencidas, a lo más una vez por minuto.
// Pide el candado tomado.
func sweepLogin(now time.Time) {
	if now.Sub(loginLimiter.lastSweep) < loginSweepEvery {
		return
	}
	loginLimiter.lastSweep = now
	for _, m := range []map[string][]time.Time{loginLimiter.byIP, loginLimiter.byEmail, loginLimiter.byEmailIP} {
		for k := range m {
			recentFails(m, k, now)
		}
	}
}

// loginBlocked — ¿esta IP, este par email+IP o este email (global) ya llegaron a
// su tope de fallos?
func loginBlocked(ip, email string) bool {
	loginLimiter.Lock()
	defer loginLimiter.Unlock()
	return blockedLocked(ip, email, time.Now())
}

// blockedLocked es loginBlocked con el candado ya tomado.
func blockedLocked(ip, email string, now time.Time) bool {
	return overLimit(ip, email, loginMaxFailsEmailGlobal, now)
}

// overLimit — ¿la IP, el par cuenta+IP o la cuenta llegaron a su tope? maxAccount
// es el tope de la cuenta sumando todas las IP. Pide el candado tomado.
func overLimit(ip, email string, maxAccount int, now time.Time) bool {
	sweepLogin(now)
	if recentFails(loginLimiter.byIP, ip, now) >= loginMaxFailsIP {
		return true
	}
	if email == "" {
		return false
	}
	return recentFails(loginLimiter.byEmailIP, emailIPKey(email, ip), now) >= loginMaxFailsEmail ||
		recentFails(loginLimiter.byEmail, email, now) >= maxAccount
}

// reserveLogin anota por adelantado un fallo para la IP, el par email+IP y el
// email (si hay). Devuelve false, sin anotar nada, si alguno ya llegó a su tope.
// La función que devuelve retira ese fallo: se llama si la contraseña no falló.
func reserveLogin(ip, email string) (release func(), ok bool) {
	return reserve(ip, email, loginMaxFailsEmailGlobal)
}

// reserveCode es reserveLogin para los códigos de verificación en dos pasos. Lleva
// su propia cuenta (acertar la contraseña no la limpia) y un tope global menor:
// quien prueba códigos ya tiene la contraseña y solo hay un millón.
func reserveCode(ip, userID string) (release func(), ok bool) {
	return reserve(ip, "2fa|"+userID, codeMaxFailsUser)
}

func reserve(ip, email string, maxAccount int) (release func(), ok bool) {
	now := time.Now()
	loginLimiter.Lock()
	defer loginLimiter.Unlock()
	if overLimit(ip, email, maxAccount, now) {
		return nil, false
	}
	addFail(loginLimiter.byIP, ip, now)
	if email != "" {
		addFail(loginLimiter.byEmailIP, emailIPKey(email, ip), now)
		addFail(loginLimiter.byEmail, email, now)
	}
	return func() {
		loginLimiter.Lock()
		defer loginLimiter.Unlock()
		removeFail(loginLimiter.byIP, ip, now)
		removeFail(loginLimiter.byEmailIP, emailIPKey(email, ip), now)
		removeFail(loginLimiter.byEmail, email, now)
	}, true
}

// removeFail quita de m[key] un fallo anotado en `at`. Pide el candado tomado.
func removeFail(m map[string][]time.Time, key string, at time.Time) {
	i := slices.IndexFunc(m[key], at.Equal)
	if i < 0 {
		return
	}
	if m[key] = slices.Delete(m[key], i, i+1); len(m[key]) == 0 {
		delete(m, key)
	}
}

func addFail(m map[string][]time.Time, key string, now time.Time) {
	if _, known := m[key]; !known && len(m) >= loginMaxKeys {
		return
	}
	m[key] = append(m[key], now)
}

// loginSucceeded limpia solo el contador del par email+IP que entró bien.
func loginSucceeded(email, ip string) {
	loginLimiter.Lock()
	defer loginLimiter.Unlock()
	delete(loginLimiter.byEmailIP, emailIPKey(email, ip))
}

// sessionResponse — {user: ...}. La sesión vive en una cookie HttpOnly.
func sessionResponse(u *models.SessionUser) gin.H {
	return gin.H{"user": u}
}

// Login — POST /api/auth/login {email, password}. Responde {user} con la sesión
// abierta o, si falta el segundo paso, {twoFactor: "code" | "setup"} sin sesión.
func Login(c *gin.Context) {
	ip := c.ClientIP()
	if loginBlocked(ip, "") {
		tooManyLogins(c)
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !bindJSON(c, &in) {
		return
	}
	email := normalizeLoginEmail(in.Email)
	// Mismo 429 exista o no el email: el bloqueo no revela qué cuentas existen.
	release, ok := reserveLogin(ip, email)
	if !ok {
		tooManyLogins(c)
		return
	}
	u, err := models.Authenticate(email, in.Password)
	if errors.Is(err, models.ErrNotFound) {
		if err := models.RecordLoginFailure(email, ip); err != nil {
			log.Printf("Registrar intento de login fallido: %v", err)
		}
		problem(c, http.StatusUnauthorized, "El email o la contraseña no son válidos.")
		return
	}
	release()
	if err != nil {
		respondError(c, err, "login")
		return
	}
	loginSucceeded(email, ip)
	u.IP = ip
	if u.TwoFactor || u.TwoFactorRequired {
		startChallenge(c, u)
		return
	}
	startSession(c, u, false)
}

// startSession registra la entrada, abre la sesión y responde con el usuario.
func startSession(c *gin.Context, u *models.SessionUser, backupCode bool) {
	if err := models.RecordLogin(u, backupCode); err != nil {
		respondError(c, err, "login")
		return
	}
	if err := auth.Login(c.Writer, c.Request, u.ID, u.SessionVersion); err != nil {
		respondError(c, err, "login")
		return
	}
	c.JSON(http.StatusOK, sessionResponse(u))
}

func tooManyLogins(c *gin.Context) {
	problem(c, http.StatusTooManyRequests, "Demasiados intentos fallidos. Espera unos minutos e intenta de nuevo.")
}

// Me — GET /api/auth/me (y POST /api/auth/refresh-token por compatibilidad):
// devuelve la sesión actual o 401.
func Me(c *gin.Context) {
	u := currentUser(c)
	if u == nil {
		problem(c, http.StatusUnauthorized, "Se requiere una sesión válida.")
		return
	}
	c.JSON(http.StatusOK, sessionResponse(u))
}

// endSession cierra la sesión: borra la cookie del navegador y sube la versión
// de sesiones del usuario, así que también dejan de valer sus cookies en
// cualquier otro dispositivo (KAN-143). La cookie se borra aunque falle la base.
func endSession(c *gin.Context) error {
	var err error
	if u := currentUser(c); u != nil {
		err = models.InvalidateSessions(u)
	}
	return errors.Join(err, auth.Logout(c.Writer, c.Request))
}

// Logout — POST /api/auth/logout.
func Logout(c *gin.Context) {
	if err := endSession(c); err != nil {
		respondError(c, err, "logout")
		return
	}
	c.Status(http.StatusNoContent)
}

// LogoutPage — POST /logout (formulario del menú de usuario, sin JavaScript):
// cierra la sesión y manda al login.
func LogoutPage(c *gin.Context) {
	if err := endSession(c); err != nil {
		respondError(c, err, "logout")
		return
	}
	c.Redirect(http.StatusSeeOther, "/login")
}

// LogoutRedirect — GET /logout. Ya NO cierra la sesión: un GET que cambia estado
// se puede disparar desde otro sitio (CSRF, p. ej. una imagen). Solo manda a
// /login (que, con sesión abierta, lleva al dashboard). Para salir se usa POST.
func LogoutRedirect(c *gin.Context) {
	c.Redirect(http.StatusFound, "/login")
}
