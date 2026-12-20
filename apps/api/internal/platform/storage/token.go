package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Links de envio e de download funcionam como URL pré-assinada: credencial temporária que nunca vai para log
// (o log de acesso grava só o padrão da rota). Formato: propósito | empresa | pessoa | documento | expiração,
// assinado com HMAC-SHA256.

type Purpose byte

const (
	PurposeUpload   Purpose = 1
	PurposeDownload Purpose = 2
	// PurposeCustomerDownload: download pelo portal do cliente (ADR 0031); revalida a publicação ao baixar.
	PurposeCustomerDownload Purpose = 3
	// Foto do chamado (ADR 0033): envio pelo cliente e download pela equipe, cada um com a sua revalidação.
	PurposeCustomerUpload      Purpose = 4
	PurposeTicketPhotoDownload Purpose = 5
	// PurposeTicketPhotoUpload: envio de foto da equipe no chamado (ADR 0043); revalida ticket.record.write ao receber.
	PurposeTicketPhotoUpload Purpose = 6
)

// Claims são os dados carregados pelo link.
type Claims struct {
	Purpose    Purpose
	TenantID   uuid.UUID
	UserID     uuid.UUID
	DocumentID uuid.UUID
	Expires    time.Time
}

// ErrBadToken cobre assinatura inválida, propósito errado, formato ruim e link vencido.
var ErrBadToken = errors.New("storage: link inválido ou vencido")

// Signer assina e confere links. A chave vem de STORAGE_SIGNING_KEY.
type Signer struct{ key []byte }

func NewSigner(key []byte) Signer { return Signer{key: append([]byte(nil), key...)} }

const payloadLen = 1 + 16*3 + 8

func (s Signer) Sign(c Claims) string {
	buf := make([]byte, payloadLen, payloadLen+sha256.Size)
	buf[0] = byte(c.Purpose)
	copy(buf[1:17], c.TenantID[:])
	copy(buf[17:33], c.UserID[:])
	copy(buf[33:49], c.DocumentID[:])
	binary.BigEndian.PutUint64(buf[49:57], uint64(c.Expires.Unix()))
	m := hmac.New(sha256.New, s.key)
	m.Write(buf)
	return base64.RawURLEncoding.EncodeToString(m.Sum(buf))
}

func (s Signer) Verify(token string, want Purpose, now time.Time) (Claims, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != payloadLen+sha256.Size {
		return Claims{}, ErrBadToken
	}
	m := hmac.New(sha256.New, s.key)
	m.Write(raw[:payloadLen])
	if !hmac.Equal(m.Sum(nil), raw[payloadLen:]) || Purpose(raw[0]) != want {
		return Claims{}, ErrBadToken
	}
	c := Claims{Purpose: want, Expires: time.Unix(int64(binary.BigEndian.Uint64(raw[49:57])), 0)}
	copy(c.TenantID[:], raw[1:17])
	copy(c.UserID[:], raw[17:33])
	copy(c.DocumentID[:], raw[33:49])
	if !now.Before(c.Expires) {
		return Claims{}, ErrBadToken
	}
	return c, nil
}
