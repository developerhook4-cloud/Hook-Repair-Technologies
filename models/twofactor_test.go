package models

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Vectores del RFC 6238, apéndice B (SHA-1), con sus últimos 6 dígitos.
func TestTotpCodeCumpleElRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := totpCode(secret, unix/totpPeriod); got != want {
			t.Errorf("T=%d: %s, quiero %s", unix, got, want)
		}
	}
}

func TestMatchTotpSoloAceptaUnPeriodoDeTolerancia(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(1234567890, 0)
	current := now.Unix() / totpPeriod
	for offset, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		step, ok := matchTotp(secret, totpCode(secret, current+offset), now)
		if ok != want || (ok && step != current+offset) {
			t.Errorf("periodo %+d: ok=%v step=%d, quiero %v", offset, ok, step, want)
		}
	}
	for _, code := range []string{"", "12345", "abcdef"} {
		if _, ok := matchTotp(secret, code, now); ok {
			t.Errorf("aceptó %q", code)
		}
	}
}

func useTotpKey(t *testing.T, key string) {
	t.Helper()
	t.Cleanup(InitTwoFactor) // corre después de que Setenv restaure el valor
	t.Setenv("APP_ENV", "")
	t.Setenv("RAILWAY_ENVIRONMENT", "")
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "")
	t.Setenv("TOTP_ENC_KEY", key)
	InitTwoFactor()
}

func testTotpKey(fill string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(fill, totpKeyLen)))
}

func TestSecretoCifradoSoloAbreParaSuUsuarioYSuClave(t *testing.T) {
	useTotpKey(t, testTotpKey("a"))
	sealed := sealSecret("7", []byte("secreto"))
	if strings.Contains(sealed, base64.StdEncoding.EncodeToString([]byte("secreto"))) || sealed == sealSecret("7", []byte("secreto")) {
		t.Error("el secreto debe ir cifrado y con un nonce distinto cada vez")
	}
	if got, err := openSecret("7", sealed); err != nil || string(got) != "secreto" {
		t.Errorf("openSecret = %q, %v", got, err)
	}
	if _, err := openSecret("8", sealed); err == nil {
		t.Error("abrió con el id de otro usuario")
	}
	useTotpKey(t, testTotpKey("b"))
	if _, err := openSecret("7", sealed); err == nil {
		t.Error("abrió con otra clave")
	}
}

func TestSinClaveNoSePuedeConfigurar(t *testing.T) {
	useTotpKey(t, "")
	var conflict *ConflictError
	if _, err := NewTwoFactor(&SessionUser{ID: "1"}); !errors.As(err, &conflict) {
		t.Errorf("err = %v, quiero ConflictError", err)
	}
	if _, err := openSecret("1", "x"); err == nil {
		t.Error("sin clave no debe abrir ningún secreto")
	}
}

func TestInitTwoFactorTerminaConClaveInvalida(t *testing.T) {
	if os.Getenv("HOOK_TEST_FATAL") == "1" {
		InitTwoFactor()
		return
	}
	for _, tc := range []struct{ env, key string }{
		{"production", ""}, {"production", "corta"}, {"", "no es base64"}, {"", "Y29ydGE="},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=TestInitTwoFactorTerminaConClaveInvalida")
		cmd.Env = append(os.Environ(), "HOOK_TEST_FATAL=1", "APP_ENV="+tc.env, "TOTP_ENC_KEY="+tc.key)
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "TOTP_ENC_KEY") {
			t.Errorf("%+v debía terminar con error: %v %s", tc, err, out)
		}
	}
}

func TestNormalizeCodeAceptaElCodigoComoSeMuestra(t *testing.T) {
	code := strings.Repeat("ABCD", backupCodeLen/backupCodeGroup)
	if got := normalizeCode(" " + strings.ToLower(groupCode(code)) + " "); got != code {
		t.Errorf("normalizeCode = %q, quiero %q", got, code)
	}
	if got := normalizeCode("123 456"); got != "123456" {
		t.Errorf("normalizeCode = %q", got)
	}
}
