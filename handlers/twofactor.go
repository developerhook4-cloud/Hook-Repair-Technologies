package handlers

import (
	"encoding/base64"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"rsc.io/qr"

	"hook-repair/auth"
	"hook-repair/models"
)

// Verificación en dos pasos. El login con contraseña correcta no abre sesión si
// la cuenta la usa o la necesita: deja un paso pendiente (auth.Challenge) que se
// completa con VerifyTwoFactor o, la primera vez, con SetupTwoFactor y
// ConfirmTwoFactor.

// Valores de "twoFactor" en la respuesta del login.
const (
	stepCode  = "code"  // falta escribir el código
	stepSetup = "setup" // falta configurar la app de códigos
)

func startChallenge(c *gin.Context, u *models.SessionUser) {
	// Una sesión abierta de otra cuenta no debe mezclarse con este inicio.
	if currentUser(c) != nil {
		if err := auth.Logout(c.Writer, c.Request); err != nil {
			respondError(c, err, "2fa")
			return
		}
	}
	step := stepSetup
	if u.TwoFactor {
		step = stepCode
	}
	if err := auth.StartChallenge(c.Writer, c.Request, auth.Challenge{UserID: u.ID, Version: u.SessionVersion}); err != nil {
		respondError(c, err, "2fa")
		return
	}
	c.JSON(http.StatusOK, gin.H{"twoFactor": step})
}

// challengeUser carga al usuario del paso pendiente. Si caducó o su cuenta cambió
// desde que puso la contraseña, responde 401 y devuelve nil.
func challengeUser(c *gin.Context) (*models.SessionUser, auth.Challenge) {
	ch, ok := auth.ReadChallenge(c.Request)
	if !ok {
		challengeExpired(c)
		return nil, ch
	}
	u, err := models.GetSessionUser(ch.UserID)
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		respondError(c, err, "2fa")
		return nil, ch
	}
	if err != nil || u.SessionVersion != ch.Version {
		challengeExpired(c)
		return nil, ch
	}
	u.IP = c.ClientIP()
	return u, ch
}

func challengeExpired(c *gin.Context) {
	problem(c, http.StatusUnauthorized, "Pasó demasiado tiempo. Empieza de nuevo.")
}

// tryCode corre check contando el intento en el límite de códigos de la cuenta.
// Devuelve false si ya respondió con un error.
func tryCode(c *gin.Context, u *models.SessionUser, check func() error) bool {
	release, ok := reserveCode(c.ClientIP(), u.ID)
	if !ok {
		tooManyLogins(c)
		return false
	}
	err := check()
	if !errors.Is(err, models.ErrWrongCode) && !errors.Is(err, models.ErrWrongPassword) {
		release()
	}
	if errors.Is(err, models.ErrSessionRevoked) {
		challengeExpired(c)
		return false
	}
	if err != nil {
		respondError(c, err, "2fa")
		return false
	}
	return true
}

// VerifyTwoFactor — POST /api/auth/2fa/verify {code}: segundo paso del login.
func VerifyTwoFactor(c *gin.Context) {
	var in struct {
		Code string `json:"code"`
	}
	if !bindJSON(c, &in) {
		return
	}
	u, _ := challengeUser(c)
	if u == nil {
		return
	}
	var backup bool
	if !tryCode(c, u, func() (err error) { backup, err = models.VerifySecondFactor(u, in.Code); return err }) {
		return
	}
	clearChallenge(c)
	startSession(c, u, backup)
}

// identityRequest — contraseña y código para cambiar la verificación propia.
type identityRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// confirmIdentity exige la contraseña (y el código, si ya lo usa) del usuario
// con sesión. Devuelve false si ya respondió.
func confirmIdentity(c *gin.Context, u *models.SessionUser) bool {
	var in identityRequest
	if !bindJSON(c, &in) {
		return false
	}
	return tryCode(c, u, func() error { return models.ConfirmIdentity(u, in.Password, in.Code) })
}

// SetupTwoFactor — POST /api/auth/2fa/setup: genera el secreto y su código QR.
// Con sesión (Perfil) pide {password, code}; sin ella solo vale en el paso
// pendiente de una cuenta que todavía no tiene verificación.
func SetupTwoFactor(c *gin.Context) {
	u := currentUser(c)
	if u != nil {
		if !confirmIdentity(c, u) {
			return
		}
	} else {
		if u, _ = challengeUser(c); u == nil {
			return
		}
		if u.TwoFactor {
			problem(c, http.StatusForbidden, "Tu cuenta ya tiene verificación en dos pasos. Escribe el código de tu app.")
			return
		}
	}
	setup, err := models.NewTwoFactor(u)
	if err != nil {
		respondError(c, err, "2fa")
		return
	}
	code, err := qr.Encode(setup.URI, qr.M)
	if err != nil {
		respondError(c, err, "2fa")
		return
	}
	if err := auth.StartChallenge(c.Writer, c.Request, auth.Challenge{UserID: u.ID, Version: u.SessionVersion, Secret: setup.Sealed}); err != nil {
		respondError(c, err, "2fa")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"secret": setup.Secret,
		"qr":     "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	})
}

// ConfirmTwoFactor — POST /api/auth/2fa/confirm {code}: activa el secreto de
// SetupTwoFactor, abre (o renueva) la sesión y devuelve los códigos de respaldo.
func ConfirmTwoFactor(c *gin.Context) {
	var in struct {
		Code string `json:"code"`
	}
	if !bindJSON(c, &in) {
		return
	}
	u, ch := challengeUser(c)
	if u == nil {
		return
	}
	if ch.Secret == "" {
		problem(c, http.StatusBadRequest, "Primero genera el código QR.")
		return
	}
	var version int64
	var backupCodes []string
	if !tryCode(c, u, func() (err error) {
		version, backupCodes, err = models.EnableTwoFactor(u, ch.Secret, in.Code)
		return err
	}) {
		return
	}
	clearChallenge(c)
	if currentUser(c) == nil {
		if err := models.RecordLogin(u, false); err != nil {
			respondError(c, err, "login")
			return
		}
	}
	if err := auth.Login(c.Writer, c.Request, u.ID, version); err != nil {
		respondError(c, err, "login")
		return
	}
	c.JSON(http.StatusOK, gin.H{"backupCodes": backupCodes})
}

func clearChallenge(c *gin.Context) {
	if err := auth.ClearChallenge(c.Writer, c.Request); err != nil {
		log.Printf("Borrar cookie de verificación en dos pasos: %v", err)
	}
}

// DisableTwoFactor — POST /api/users/me/2fa/disable {password, code}.
func DisableTwoFactor(c *gin.Context) {
	u := currentUser(c)
	if !confirmIdentity(c, u) {
		return
	}
	version, err := models.DisableTwoFactor(u)
	if err != nil {
		respondError(c, err, "2fa")
		return
	}
	if err := auth.Login(c.Writer, c.Request, u.ID, version); err != nil {
		respondError(c, err, "2fa")
		return
	}
	mutation(c, http.StatusOK, u.ID, "Verificación en dos pasos desactivada.")
}

// RegenerateBackupCodes — POST /api/users/me/2fa/backup-codes {password, code}.
func RegenerateBackupCodes(c *gin.Context) {
	u := currentUser(c)
	if !confirmIdentity(c, u) {
		return
	}
	codes, err := models.RegenerateBackupCodes(u)
	if err != nil {
		respondError(c, err, "2fa")
		return
	}
	c.JSON(http.StatusOK, gin.H{"backupCodes": codes})
}

// ResetUserTwoFactor — DELETE /api/:orgId/users/:id/2fa: para quien perdió su teléfono.
func ResetUserTwoFactor(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	resetTwoFactor(c, orgOf(c), id)
}

// ResetOrganizationUserTwoFactor — DELETE /api/organizations/:id/users/:userId/2fa.
func ResetOrganizationUserTwoFactor(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	userID, ok := idParam(c, "userId")
	if !ok {
		return
	}
	resetTwoFactor(c, id, userID)
}

func resetTwoFactor(c *gin.Context, orgID, userID string) {
	if err := models.ResetTwoFactor(currentUser(c), orgID, userID); err != nil {
		respondError(c, err, "user")
		return
	}
	mutation(c, http.StatusOK, userID, "Verificación en dos pasos restablecida.")
}
