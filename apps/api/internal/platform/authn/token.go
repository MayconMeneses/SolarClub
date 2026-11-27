package authn

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"
)

// CookieName usa o prefixo __Host-: exige Secure, Path=/ e proíbe Domain.
const CookieName = "__Host-session"

// SessionToken é o valor opaco do cookie (32 bytes aleatórios). O banco guarda só o SHA-256.
type SessionToken struct {
	Value string
	Hash  []byte
}

func NewSessionToken() (SessionToken, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return SessionToken{}, err
	}
	v := base64.RawURLEncoding.EncodeToString(b[:])
	return SessionToken{Value: v, Hash: HashToken(v)}, nil
}

func HashToken(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

// SessionCookie monta o cookie da sessão. Secure é sempre verdadeiro: não existe opção para desligar.
func SessionCookie(token string, absoluteExpiry time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  absoluteExpiry,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

// ClearedSessionCookie apaga o cookie no navegador.
func ClearedSessionCookie() *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// CSRF deriva o token CSRF do hash do token de sessão com HMAC: muda junto com a rotação da sessão
// e não precisa ser guardado no banco.
type CSRF struct{ secret []byte }

func NewCSRF(secret []byte) CSRF { return CSRF{secret: secret} }

func (c CSRF) Token(sessionTokenHash []byte) string {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte("csrf:v1:"))
	mac.Write(sessionTokenHash)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (c CSRF) Valid(sessionTokenHash []byte, received string) bool {
	return received != "" && hmac.Equal([]byte(c.Token(sessionTokenHash)), []byte(received))
}
