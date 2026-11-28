// Package storage guarda arquivos de documentos (Especificação Técnica §9.3, docs/adr/0013).
//
// Regras: chaves sempre geradas pelo servidor ("<tenant>/<documento>"), nunca a partir do nome enviado pelo
// cliente; escrita em arquivo temporário com SHA-256 calculado no caminho e renomeação só no fim; tamanho limitado
// ao declarado. O driver "local" (a própria API faz o papel do bucket) é só para desenvolvimento e testes; em
// produção a configuração recusa iniciar com ele (fail closed). O driver S3 depende da escolha do provedor.
package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// ErrTooLarge: o corpo passou do tamanho declarado.
var ErrTooLarge = errors.New("storage: arquivo maior que o declarado")

// ErrExists: já existe objeto nesta chave (upload é de uso único).
var ErrExists = errors.New("storage: objeto já existe")

// Store é o contrato mínimo de um armazenamento de objetos privado.
type Store interface {
	// Put grava no máximo max bytes de r em key e devolve tamanho e SHA-256 do que foi gravado.
	Put(ctx context.Context, key string, r io.Reader, max int64) (int64, [32]byte, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

var keyRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Key monta a chave do objeto: empresa e documento, ambos UUID gerados pelo servidor.
func Key(tenantID, documentID fmt.Stringer) string {
	return tenantID.String() + "/" + documentID.String()
}

// Local guarda os objetos numa pasta do disco (desenvolvimento e testes).
type Local struct{ Dir string }

func (l Local) path(key string) (string, error) {
	if !keyRe.MatchString(key) {
		return "", fmt.Errorf("storage: chave inválida")
	}
	return filepath.Join(l.Dir, filepath.FromSlash(key)), nil
}

func (l Local) Put(_ context.Context, key string, r io.Reader, max int64) (int64, [32]byte, error) {
	var sum [32]byte
	dst, err := l.path(key)
	if err != nil {
		return 0, sum, err
	}
	if _, err := os.Stat(dst); err == nil {
		return 0, sum, ErrExists
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return 0, sum, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".upload-*")
	if err != nil {
		return 0, sum, err
	}
	defer os.Remove(tmp.Name()) // sem efeito depois da renomeação
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, max+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, sum, err
	}
	if n > max {
		return 0, sum, ErrTooLarge
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return 0, sum, err
	}
	copy(sum[:], h.Sum(nil))
	return n, sum, nil
}

func (l Local) Open(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.path(key)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

func (l Local) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
