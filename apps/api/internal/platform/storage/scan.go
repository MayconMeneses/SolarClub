package storage

import (
	"bytes"
	"context"
	"io"
)

// AllowedTypes: só PDF, JPEG e PNG (ADR 0013). Nada de SVG/HTML: são servidos pela mesma origem e virariam XSS.
var AllowedTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true}

// MatchesType confere os bytes iniciais (magic bytes) contra o tipo declarado.
func MatchesType(contentType string, head []byte) bool {
	switch contentType {
	case "application/pdf":
		return bytes.HasPrefix(head, []byte("%PDF-"))
	case "image/jpeg":
		return bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF})
	case "image/png":
		return bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	}
	return false
}

// Scanner examina o conteúdo antes de o documento ficar disponível. Em produção será um antivírus de verdade
// (provedor ainda não escolhido: BLOCKED, ADR 0013).
type Scanner interface {
	// Scan devolve clean=false com o motivo quando o arquivo deve ser recusado.
	Scan(ctx context.Context, r io.Reader) (clean bool, reason string, err error)
}

// DevScanner NÃO é antivírus: só recusa o arquivo de teste EICAR, para exercitar o caminho de recusa.
// A configuração impede seu uso em produção.
type DevScanner struct{}

var eicar = []byte(`X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`)

func (DevScanner) Scan(_ context.Context, r io.Reader) (bool, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return false, "", err
	}
	if bytes.Contains(data, eicar) {
		return false, "malware_test_signature", nil
	}
	return true, "", nil
}
