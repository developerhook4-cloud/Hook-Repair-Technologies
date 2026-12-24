package handlers

import (
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"hook-repair/auth"
	"hook-repair/env"
	"hook-repair/models"
)

const ctxUser = "session_user"

// currentUser devuelve el usuario con sesión (o nil).
func currentUser(c *gin.Context) *models.SessionUser {
	if v, ok := c.Get(ctxUser); ok {
		if u, ok := v.(*models.SessionUser); ok {
			return u
		}
	}
	return nil
}

// contentSecurityPolicy — solo recursos propios y nada en línea. data: es para el
// QR de la verificación en dos pasos. Los anchos calculados en JS se ponen con
// element.style, que la política permite; un atributo style="" no se aplicaría.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'self'"

// SecurityHeaders — encabezados de seguridad.
// Todo (JS, CSS, fuentes, íconos) se sirve desde el propio servidor, así que
// la política puede quedarse en 'self'.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		// HSTS solo en producción (HTTPS garantizado); en local rompería http://localhost.
		if env.IsProduction() {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// TrustedProxies — proxies de confianza, de la variable TRUSTED_PROXIES (lista
// separada por comas de CIDR o IP sueltas). main.go la pasa a
// gin.SetTrustedProxies; aquí se usa también para decidir si se cree en
// X-Forwarded-Host. Vacía (nil) = no se confía en nadie: gin usa la IP de la
// conexión (RemoteIP) y nadie puede falsear su IP con X-Forwarded-For (KAN-155).
// Detrás de Railway hay que configurarla o todos los clientes compartirán la IP
// del proxy.
var TrustedProxies = parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))

func init() {
	if env.IsProduction() && len(TrustedProxies) == 0 {
		log.Print("AVISO: TRUSTED_PROXIES vacío en producción: se usa la IP de la conexión (la del proxy) como IP del cliente; el límite de login por IP quedaría compartido. Configúralo con la red del proxy.")
	}
}

// parseTrustedProxies convierte "10.0.0.0/8, 1.2.3.4" en una lista de entradas
// válidas (CIDR o IP sin máscara); ignora vacías y basura. nil si no queda ninguna.
func parseTrustedProxies(raw string) []string {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			if _, _, err := net.ParseCIDR(s); err != nil {
				continue
			}
		} else if net.ParseIP(s) == nil {
			continue
		}
		out = append(out, s)
	}
	return out
}

// netsFrom pasa las entradas (CIDR o IP sueltas) a redes.
func netsFrom(entries []string) []*net.IPNet {
	var nets []*net.IPNet
	for _, s := range entries {
		if !strings.Contains(s, "/") {
			if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
				s += "/32"
			} else {
				s += "/128"
			}
		}
		if _, n, err := net.ParseCIDR(s); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

func netsContain(nets []*net.IPNet, ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

var trustedNets = sync.OnceValue(func() []*net.IPNet { return netsFrom(TrustedProxies) })

// fromTrustedProxy dice si la conexión directa viene de un proxy de confianza.
func fromTrustedProxy(c *gin.Context) bool {
	return netsContain(trustedNets(), net.ParseIP(c.RemoteIP()))
}

// hostOf saca el host (con puerto) de un Origin o Referer; "" si no es una URL válida.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Host
}

// SameOrigin — defensa contra CSRF. En las peticiones que cambian estado
// (POST, PUT, PATCH, DELETE) a /api/* y POST /logout exige que el encabezado
// Origin (o, si falta, Referer) sea del mismo host que la petición; los
// navegadores siempre mandan Origin en esos métodos. Sin ninguno de los dos, o
// de otro host, responde 403. El host esperado es el de la petición
// (c.Request.Host) y, si la conexión viene de un proxy de confianza, también
// X-Forwarded-Host. Las peticiones de lectura (GET/HEAD) no se tocan.
func SameOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			c.Next()
			return
		}
		if p := c.Request.URL.Path; !IsAPIPath(p) && p != "/logout" {
			c.Next()
			return
		}
		got := ""
		if origin := c.GetHeader("Origin"); origin != "" {
			got = hostOf(origin) // "null" u otro valor raro no da host: se rechaza
		} else if ref := c.GetHeader("Referer"); ref != "" {
			got = hostOf(ref)
		}
		if got != "" {
			if strings.EqualFold(got, c.Request.Host) {
				c.Next()
				return
			}
			if fh := c.GetHeader("X-Forwarded-Host"); fh != "" && fromTrustedProxy(c) {
				// Puede traer varios valores separados por coma: vale el primero.
				if strings.EqualFold(got, strings.TrimSpace(strings.Split(fh, ",")[0])) {
					c.Next()
					return
				}
			}
		}
		problem(c, http.StatusForbidden, "Solicitud rechazada (origen no válido).")
	}
}

// LoadUser lee la sesión y, si hay, carga al usuario (activo, con rol y
// organización activos) en el contexto. Si ya no es válido, o la versión de
// sesiones de la cookie ya no es la de la base (logout, cambio de contraseña,
// desactivación: KAN-143), borra la sesión. También si le falta la verificación en
// dos pasos (p. ej. lo acaban de hacer administrador): la configura al entrar.
func LoadUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		if id, version := auth.Session(c.Request); id != "" {
			u, err := models.GetSessionUser(id)
			switch {
			case err == nil && u.SessionVersion == version && !u.MissingTwoFactor():
				u.IP = c.ClientIP()
				c.Set(ctxUser, u)
				if err := auth.Touch(c.Writer, c.Request); err != nil {
					log.Printf("Renovar cookie de sesión del usuario %s: %v", id, err)
				}
			case err != nil && !errors.Is(err, models.ErrNotFound):
				if IsAPIPath(c.Request.URL.Path) {
					respondError(c, err, "session")
					return
				}
				log.Printf("Cargar sesión del usuario %s: %v", id, err)
			default:
				if err := auth.Logout(c.Writer, c.Request); err != nil {
					log.Printf("Borrar cookie de sesión del usuario %s: %v", id, err)
				}
			}
		}
		c.Next()
	}
}

// RequireAPIAuth — 401 si no hay sesión.
func RequireAPIAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if currentUser(c) == nil {
			problem(c, http.StatusUnauthorized, "Se requiere una sesión válida.")
			return
		}
		c.Next()
	}
}

// RequirePermission — 403 si el rol no tiene el permiso.
func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !currentUser(c).Can(permission) {
			problem(c, http.StatusForbidden, "No tienes permiso para esta acción.")
			return
		}
		c.Next()
	}
}

// RequirePlatform — 403 si el usuario no es de la organización de plataforma
// (administración de todas las organizaciones).
func RequirePlatform() gin.HandlerFunc {
	return func(c *gin.Context) {
		if u := currentUser(c); u == nil || !u.IsPlatform {
			problem(c, http.StatusForbidden, "Esta sección es solo para la administración de la plataforma.")
			return
		}
		c.Next()
	}
}

// RequireOrgAdmin — 403 si el usuario no es administrador de su organización
// (puede editar usuarios y roles).
func RequireOrgAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !currentUser(c).IsAdmin() {
			problem(c, http.StatusForbidden, "Solo los administradores de la organización pueden hacer esto.")
			return
		}
		c.Next()
	}
}

// RequireTenant — el :orgId de la ruta debe ser la organización del usuario.
func RequireTenant() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := currentUser(c)
		if u == nil {
			problem(c, http.StatusUnauthorized, "Se requiere una sesión válida.")
			return
		}
		if !strings.EqualFold(c.Param("orgId"), u.OrganizationID) {
			problem(c, http.StatusForbidden, "El usuario no pertenece a esta organización.")
			return
		}
		c.Next()
	}
}

// RequirePage — manda al login si no hay sesión.
func RequirePage() gin.HandlerFunc {
	return func(c *gin.Context) {
		if currentUser(c) == nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequirePagePlatform — si no es de la organización de plataforma, de regreso
// al dashboard.
func RequirePagePlatform() gin.HandlerFunc {
	return func(c *gin.Context) {
		if u := currentUser(c); u == nil || !u.IsPlatform {
			c.Redirect(http.StatusFound, "/dashboard")
			c.Abort()
			return
		}
		c.Next()
	}
}

// RequirePagePermission — sin el permiso, de regreso al dashboard.
func RequirePagePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !currentUser(c).Can(permission) {
			c.Redirect(http.StatusFound, "/dashboard?denied=1")
			c.Abort()
			return
		}
		c.Next()
	}
}

// MaxBodyBytes — tope del cuerpo de cualquier petición (KAN-158).
const MaxBodyBytes = 1 << 20 // 1 MiB

// BodyLimit rechaza cuerpos mayores a maxBytes: 413 si el Content-Length ya lo
// delata; si no viene (chunked), MaxBytesReader corta al leer y bindJSON /
// statusFromRequest responden 413.
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			problem(c, http.StatusRequestEntityTooLarge, msgBodyTooLarge)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}

// NoStore evita que el navegador o un proxy guarden páginas y respuestas de
// la API (llevan datos de la sesión).
func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// StaticCache pone Cache-Control a /static: con ?v=<build> (lo agrega el
// helper de plantillas "asset") el archivo es inmutable; sin versión, 1 hora.
func StaticCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Query("v") != "" {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			c.Header("Cache-Control", "public, max-age=3600")
		}
		c.Next()
	}
}
