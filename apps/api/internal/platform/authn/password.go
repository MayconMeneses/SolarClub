// Package authn cuida de senha (Argon2id), tokens de sessão, CSRF e limite de tentativas.
package authn

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Parâmetros Argon2id recomendados pela OWASP (Password Storage Cheat Sheet): m=19 MiB, t=2, p=1.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32

	// PasswordMinLen segue a Especificação Técnica §12.1 (fator único: mínimo 15 caracteres).
	PasswordMinLen = 15
	PasswordMaxLen = 128
)

var (
	ErrWeakPassword    = fmt.Errorf("senha precisa ter entre %d e %d caracteres", PasswordMinLen, PasswordMaxLen)
	errMalformedHash   = errors.New("authn: hash Argon2id malformado")
	errHashParamsLimit = errors.New("authn: parâmetros Argon2id fora do limite aceito")
)

// Hasher limita quantos hashes rodam ao mesmo tempo: cada um usa 19 MiB, e uma rajada de logins
// sem limite esgotaria a memória.
type Hasher struct {
	slots     chan struct{}
	dummyHash string
}

func NewHasher(concurrency int) (*Hasher, error) {
	h := &Hasher{slots: make(chan struct{}, concurrency)}
	dummy, err := h.Hash(context.Background(), "senha-ficticia-para-equalizar-tempo")
	if err != nil {
		return nil, err
	}
	h.dummyHash = dummy
	return h, nil
}

// ValidatePolicy confere o tamanho em caracteres (passphrases e gerenciadores de senha são bem-vindos).
func ValidatePolicy(password string) error {
	n := utf8.RuneCountInString(password)
	if n < PasswordMinLen || n > PasswordMaxLen {
		return ErrWeakPassword
	}
	return nil
}

// Hash devolve a string PHC: $argon2id$v=19$m=19456,t=2,p=1$<sal>$<hash>.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	h.release()
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// Verify compara em tempo constante. phc vazio (usuário inexistente ou sem senha) verifica contra um hash
// fictício e devolve false, para o tempo de resposta não revelar se a conta existe.
func (h *Hasher) Verify(ctx context.Context, password, phc string) (bool, error) {
	if phc == "" {
		_, err := h.verify(ctx, password, h.dummyHash)
		return false, err
	}
	return h.verify(ctx, password, phc)
}

func (h *Hasher) verify(ctx context.Context, password, phc string) (bool, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, errMalformedHash
	}
	// Teto contra hash adulterado que force custo absurdo.
	if m < 8*1024 || m > 256*1024 || t < 1 || t > 10 || p < 1 || p > 8 {
		return false, errHashParamsLimit
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false, errMalformedHash
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false, errMalformedHash
	}
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	h.release()
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func (h *Hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hasher) release() { <-h.slots }
