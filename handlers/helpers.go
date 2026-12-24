package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"hook-repair/models"
)

var problemTitles = map[int]string{
	http.StatusBadRequest:            "Solicitud inválida",
	http.StatusUnauthorized:          "Sesión no autorizada",
	http.StatusForbidden:             "Acceso denegado",
	http.StatusNotFound:              "No encontrado",
	http.StatusMethodNotAllowed:      "Método no permitido",
	http.StatusConflict:              "Conflicto",
	http.StatusRequestEntityTooLarge: "Cuerpo de la solicitud demasiado grande",
	http.StatusTooManyRequests:       "Demasiadas solicitudes",
	http.StatusInternalServerError:   "Error interno del servidor",
	http.StatusServiceUnavailable:    "Servicio no disponible",
}

const unexpectedError = "Ocurrió un error inesperado. Intenta de nuevo."

func problem(c *gin.Context, status int, detail string) {
	if u := currentUser(c); status == http.StatusForbidden && u != nil {
		log.Printf("Acceso denegado: usuario %s, %s %q", u.ID, c.Request.Method, c.Request.URL.Path)
	}
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, gin.H{
		"type":   fmt.Sprintf("https://httpstatuses.com/%d", status),
		"title":  problemTitles[status],
		"status": status,
		"detail": detail,
	})
}

func IsAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func APINotFound(c *gin.Context) {
	problem(c, http.StatusNotFound, "La ruta no existe.")
}

func APIMethodNotAllowed(c *gin.Context) {
	problem(c, http.StatusMethodNotAllowed, "El método no está permitido en esta ruta.")
}

func RecoverRequest(c *gin.Context, _ any) {
	if IsAPIPath(c.Request.URL.Path) && !c.Writer.Written() {
		problem(c, http.StatusInternalServerError, unexpectedError)
		return
	}
	c.AbortWithStatus(http.StatusInternalServerError)
}

// respondError traduce los errores de models a la respuesta HTTP correcta.
func respondError(c *gin.Context, err error, what string) {
	var ve *models.ValidationError
	var ce *models.ConflictError
	var fe *models.ForbiddenError
	switch {
	case errors.As(err, &ve):
		problem(c, http.StatusBadRequest, ve.Msg)
	case errors.As(err, &ce):
		problem(c, http.StatusConflict, ce.Msg)
	case errors.As(err, &fe):
		problem(c, http.StatusForbidden, fe.Msg)
	case errors.Is(err, models.ErrNotFound):
		problem(c, http.StatusNotFound, "El registro no existe.")
	case models.IsUniqueViolation(err):
		problem(c, http.StatusConflict, "El registro ya existe.")
	default:
		log.Printf("[%s] %s %s: %v", what, c.Request.Method, c.Request.URL.Path, err)
		problem(c, http.StatusInternalServerError, unexpectedError)
	}
}

// msgBodyTooLarge — respuesta 413 (KAN-158).
const msgBodyTooLarge = "El cuerpo de la petición es demasiado grande."

// bodyTooLarge responde 413 si err viene de superar el límite de BodyLimit.
func bodyTooLarge(c *gin.Context, err error) bool {
	var mbe *http.MaxBytesError
	if !errors.As(err, &mbe) {
		return false
	}
	problem(c, http.StatusRequestEntityTooLarge, msgBodyTooLarge)
	return true
}

// bindJSON lee el cuerpo como JSON; si está mal formado responde 400.
func bindJSON(c *gin.Context, dst any) bool {
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(dst); err != nil {
		if bodyTooLarge(c, err) {
			return false
		}
		var ve *models.ValidationError
		if errors.As(err, &ve) {
			problem(c, http.StatusBadRequest, ve.Msg)
		} else {
			problem(c, http.StatusBadRequest, "El cuerpo de la petición no es válido.")
		}
		return false
	}
	return true
}

// statusFromRequest lee el estado de un PATCH .../status.
// Acepta {"active": bool}, {"isActive": bool} o ?active= / ?isActive= en la URL
// Si no viene
// nada, usa def.
func statusFromRequest(c *gin.Context, def bool) (bool, bool) {
	for _, key := range []string{"active", "isActive"} {
		if v := c.Query(key); v != "" {
			return v == "true" || v == "1", true
		}
	}
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		if !bodyTooLarge(c, err) {
			problem(c, http.StatusBadRequest, "El cuerpo de la petición no es válido.")
		}
		return false, false
	}
	if len(body) == 0 {
		return def, true
	}
	var in struct {
		Active   *bool `json:"active"`
		IsActive *bool `json:"isActive"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		problem(c, http.StatusBadRequest, "El cuerpo de la petición no es válido.")
		return false, false
	}
	switch {
	case in.Active != nil:
		return *in.Active, true
	case in.IsActive != nil:
		return *in.IsActive, true
	}
	return def, true
}

// idParam lee un parámetro de ruta que debe ser un id numérico; si no, responde 404.
func idParam(c *gin.Context, name string) (string, bool) {
	id := c.Param(name)
	if !models.IsID(id) {
		problem(c, http.StatusNotFound, "El registro no existe.")
		return "", false
	}
	return id, true
}

// mutation responde {id, message}.
func mutation(c *gin.Context, status int, id, message string) {
	c.JSON(status, gin.H{"id": id, "message": message})
}
