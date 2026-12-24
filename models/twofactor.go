package models

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- TOTP (RFC 6238) usa HMAC-SHA1; es lo que leen las apps de códigos.
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"hook-repair/db"
	"hook-repair/env"
)

// ── Verificación en dos pasos (TOTP, RFC 6238) ─────────────────────────
//
// Es obligatoria para administradores y para el personal de la plataforma, y
// opcional para los demás. El secreto se guarda cifrado con TOTP_ENC_KEY, atado
// al id del usuario; un código solo sirve una vez.

const (
	totpKeyLen    = 32 // bytes de TOTP_ENC_KEY (AES-256)
	totpSecretLen = 20 // bytes del secreto, el tamaño que recomienda el RFC 4226
	totpPeriod    = 30 // segundos que dura cada código
	totpDigits    = 6
	totpSkew      = 1 // periodos de tolerancia por relojes desfasados
	totpIssuer    = "Hook Repair"

	backupCodeCount = 10
	// backupCodeLen — letras base32 de cada código de respaldo: 120 bits, tan
	// difícil de adivinar que basta guardar su SHA-256.
	backupCodeLen   = 24
	backupCodeGroup = 4
)

// ErrWrongCode — el código de verificación no coincide, ya se usó o venció. Es
// un ValidationError (400) pero identificable con errors.Is.
var ErrWrongCode error = &ValidationError{Msg: "El código no es válido o ya se usó."}

var errTwoFactorOff = Conflict("La verificación en dos pasos no está configurada en este servidor.")

// totpCipher cifra los secretos; nil si no hay TOTP_ENC_KEY (solo fuera de producción).
var totpCipher cipher.AEAD

var base32NoPadding = base32.StdEncoding.WithPadding(base32.NoPadding)

// InitTwoFactor prepara el cifrado con TOTP_ENC_KEY (32 bytes en base64). En
// producción es OBLIGATORIA: si falta, la app no arranca. Fuera de producción, sin
// ella la verificación en dos pasos no se pide ni se puede activar.
func InitTwoFactor() {
	raw := strings.TrimSpace(os.Getenv("TOTP_ENC_KEY"))
	if raw == "" && !env.IsProduction() {
		totpCipher = nil
		log.Println("ADVERTENCIA: sin TOTP_ENC_KEY la verificación en dos pasos está apagada. Es obligatoria en producción.")
		return
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != totpKeyLen {
		log.Fatalf("TOTP_ENC_KEY es obligatoria en producción y debe ser de %d bytes en base64. Genera una con: openssl rand -base64 %d", totpKeyLen, totpKeyLen)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		log.Fatalf("TOTP_ENC_KEY: %v", err)
	}
	if totpCipher, err = cipher.NewGCMWithRandomNonce(block); err != nil {
		log.Fatalf("TOTP_ENC_KEY: %v", err)
	}
}

// sealSecret cifra el secreto para ese usuario: copiado a otra cuenta no abre.
func sealSecret(userID string, secret []byte) string {
	// #nosec G407 -- NewGCMWithRandomNonce genera el nonce y exige recibirlo nil.
	return base64.StdEncoding.EncodeToString(totpCipher.Seal(nil, nil, secret, []byte(userID)))
}

func openSecret(userID, sealed string) ([]byte, error) {
	if totpCipher == nil {
		return nil, errTwoFactorOff
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	secret, err := totpCipher.Open(nil, nil, raw, []byte(userID))
	if err != nil {
		return nil, fmt.Errorf("descifrar el secreto de 2FA del usuario %s (¿cambió TOTP_ENC_KEY?): %w", userID, err)
	}
	return secret, nil
}

// totpCode calcula el código de un periodo (RFC 4226, sección 5.3).
func totpCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, value%1_000_000)
}

// matchTotp devuelve el periodo al que corresponde el código.
func matchTotp(secret []byte, code string, now time.Time) (step int64, ok bool) {
	current := now.Unix() / totpPeriod
	for s := current - totpSkew; s <= current+totpSkew; s++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

// TwoFactorSetup — lo que hace falta para dar de alta la app de códigos.
type TwoFactorSetup struct {
	Sealed string // secreto cifrado, para la cookie del paso pendiente
	Secret string // en base32, para escribirlo a mano
	URI    string // otpauth://, el contenido del código QR
}

// NewTwoFactor genera un secreto nuevo. No guarda nada: eso lo hace
// EnableTwoFactor cuando el usuario demuestra que su app da el código correcto.
func NewTwoFactor(u *SessionUser) (TwoFactorSetup, error) {
	if totpCipher == nil {
		return TwoFactorSetup{}, errTwoFactorOff
	}
	secret := make([]byte, totpSecretLen)
	if _, err := rand.Read(secret); err != nil {
		return TwoFactorSetup{}, err
	}
	encoded := base32NoPadding.EncodeToString(secret)
	uri := url.URL{
		Scheme: "otpauth", Host: "totp", Path: "/" + totpIssuer + ":" + u.Email,
		// PathEscape: algunas apps muestran literal el "+" de url.Values.
		RawQuery: "secret=" + encoded + "&issuer=" + url.PathEscape(totpIssuer),
	}
	return TwoFactorSetup{Sealed: sealSecret(u.ID, secret), Secret: encoded, URI: uri.String()}, nil
}

// EnableTwoFactor activa el secreto pendiente si el código es correcto. Cierra
// las demás sesiones y devuelve la versión de sesiones vigente y los códigos de
// respaldo, que no se pueden volver a consultar.
func EnableTwoFactor(u *SessionUser, sealed, code string) (version int64, backupCodes []string, err error) {
	secret, err := openSecret(u.ID, sealed)
	if err != nil {
		return 0, nil, err
	}
	step, ok := matchTotp(secret, normalizeCode(code), time.Now())
	if !ok {
		return 0, nil, ErrWrongCode
	}
	err = withTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE users SET totp_secret=?, totp_last_step=?, session_version=session_version+1
			WHERE id=? AND session_version=? AND deleted_at IS NULL`, sealed, step, u.ID, u.SessionVersion)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrSessionRevoked
		}
		if backupCodes, err = replaceBackupCodes(tx, u.ID); err != nil {
			return err
		}
		return recordOwnAudit(tx, u, AuditTwoFactorOn, nil)
	})
	return u.SessionVersion + 1, backupCodes, err
}

// VerifySecondFactor comprueba un código de la app o uno de respaldo y lo gasta.
// Dice si fue de respaldo. Los fallos quedan en la bitácora.
func VerifySecondFactor(u *SessionUser, code string) (backup bool, err error) {
	code = normalizeCode(code)
	backup = len(code) == backupCodeLen
	if backup {
		err = spendBackupCode(u.ID, code)
	} else {
		err = spendTotp(u.ID, code)
	}
	if errors.Is(err, ErrWrongCode) {
		if auditErr := recordOwnAudit(db.DB, u, AuditTwoFactorFailed, nil); auditErr != nil {
			return false, auditErr
		}
	}
	return backup, err
}

func spendTotp(userID, code string) error {
	var sealed sql.NullString
	if err := db.DB.QueryRow(`SELECT totp_secret FROM users WHERE id = ?`, userID).Scan(&sealed); err != nil {
		return err
	}
	if !sealed.Valid {
		return ErrWrongCode
	}
	secret, err := openSecret(userID, sealed.String)
	if err != nil {
		return err
	}
	step, ok := matchTotp(secret, code, time.Now())
	if !ok {
		return ErrWrongCode
	}
	// Un solo UPDATE condicionado: de dos peticiones con el mismo código gana una.
	return spend(`UPDATE users SET totp_last_step=? WHERE id=? AND totp_last_step<?`, step, userID, step)
}

func spendBackupCode(userID, code string) error {
	return spend(`UPDATE user_backup_codes SET used_at=UTC_TIMESTAMP() WHERE user_id=? AND code_hash=? AND used_at IS NULL`,
		userID, hashBackupCode(code))
}

// spend corre un UPDATE que gasta un código; si no toca ninguna fila, no era válido.
func spend(query string, args ...any) error {
	res, err := db.DB.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrWrongCode
	}
	return nil
}

// ConfirmIdentity vuelve a pedir la contraseña, y el código si la cuenta lo usa,
// antes de tocar la verificación en dos pasos propia.
func ConfirmIdentity(u *SessionUser, password, code string) error {
	if err := verifyOwnPassword(u, password); err != nil {
		return err
	}
	if !u.TwoFactor {
		return nil
	}
	_, err := VerifySecondFactor(u, code)
	return err
}

// RegenerateBackupCodes cambia todos los códigos de respaldo por unos nuevos.
func RegenerateBackupCodes(u *SessionUser) (codes []string, err error) {
	if !u.TwoFactor {
		return nil, Invalid("Primero activa la verificación en dos pasos.")
	}
	err = withTx(func(tx *sql.Tx) error {
		if codes, err = replaceBackupCodes(tx, u.ID); err != nil {
			return err
		}
		return recordOwnAudit(tx, u, AuditTwoFactorCodes, nil)
	})
	return codes, err
}

// DisableTwoFactor la apaga a petición del propio usuario, si no es obligatoria.
// Cierra las demás sesiones y devuelve la versión vigente.
func DisableTwoFactor(u *SessionUser) (version int64, err error) {
	if u.TwoFactorRequired {
		return 0, Forbidden("La verificación en dos pasos es obligatoria para tu cuenta.")
	}
	if !u.TwoFactor {
		return 0, Invalid("La verificación en dos pasos ya está desactivada.")
	}
	err = withTx(func(tx *sql.Tx) error {
		if err := clearTwoFactor(tx, u.ID); err != nil {
			return err
		}
		return recordOwnAudit(tx, u, AuditTwoFactorOff, nil)
	})
	return u.SessionVersion + 1, err
}

// ResetTwoFactor la quita a otro usuario que perdió su teléfono y cierra sus
// sesiones. Si para él es obligatoria, la configura de nuevo al entrar.
func ResetTwoFactor(actor *SessionUser, orgID, userID string) error {
	if actor.ID == userID {
		return Invalid("La verificación de tu propia cuenta se cambia desde Configuración → Perfil.")
	}
	return withTx(func(tx *sql.Tx) error {
		user, err := lockTouchableUser(tx, actor, orgID, userID)
		if err != nil {
			return err
		}
		return resetTwoFactor(tx, actor, orgID, user.ID, user.Name)
	})
}

// ResetTwoFactorByEmail es ResetTwoFactor para cmd/reset-2fa: sirve cuando nadie
// puede entrar a restablecer la cuenta (p. ej. la raíz).
func ResetTwoFactorByEmail(email string) error {
	return withTx(func(tx *sql.Tx) error {
		var orgID, userID, name string
		err := tx.QueryRow(`SELECT organization_id, id, name FROM users WHERE email_live = ? FOR UPDATE`,
			strings.ToLower(strings.TrimSpace(email))).Scan(&orgID, &userID, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return resetTwoFactor(tx, &SessionUser{}, orgID, userID, name)
	})
}

func resetTwoFactor(tx *sql.Tx, actor *SessionUser, orgID, userID, name string) error {
	if err := clearTwoFactor(tx, userID); err != nil {
		return err
	}
	return recordAudit(tx, actor, auditEvent{orgID: orgID, action: AuditTwoFactorReset, entity: auditUsers, id: userID, target: name})
}

// clearTwoFactor borra el secreto y los códigos de respaldo, y cierra las sesiones.
func clearTwoFactor(tx *sql.Tx, userID string) error {
	if _, err := tx.Exec(`UPDATE users SET totp_secret=NULL, totp_last_step=0, session_version=session_version+1 WHERE id=?`, userID); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM user_backup_codes WHERE user_id=?`, userID)
	return err
}

func replaceBackupCodes(tx *sql.Tx, userID string) ([]string, error) {
	if _, err := tx.Exec(`DELETE FROM user_backup_codes WHERE user_id=?`, userID); err != nil {
		return nil, err
	}
	codes := make([]string, 0, backupCodeCount)
	for range backupCodeCount {
		code := rand.Text()[:backupCodeLen]
		if _, err := tx.Exec(`INSERT INTO user_backup_codes (user_id, code_hash) VALUES (?,?)`, userID, hashBackupCode(code)); err != nil {
			return nil, err
		}
		codes = append(codes, groupCode(code))
	}
	return codes, nil
}

func hashBackupCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// groupCode separa el código en grupos ("ABCD-EFGH-…") para leerlo mejor.
func groupCode(code string) string {
	var groups []string
	for i := 0; i < len(code); i += backupCodeGroup {
		groups = append(groups, code[i:i+backupCodeGroup])
	}
	return strings.Join(groups, "-")
}

// normalizeCode acepta el código con espacios, guiones o minúsculas.
func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}
