package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLocalPutIsSingleUseLimitedAndHashed(t *testing.T) {
	l := Local{Dir: t.TempDir()}
	key := Key(uuid.New(), uuid.New())
	data := []byte("%PDF-1.4 sintético")
	n, sum, err := l.Put(context.Background(), key, bytes.NewReader(data), int64(len(data)))
	if err != nil || n != int64(len(data)) || sum != sha256.Sum256(data) {
		t.Fatalf("put: %d %x %v", n, sum, err)
	}
	if _, _, err := l.Put(context.Background(), key, bytes.NewReader(data), 100); !errors.Is(err, ErrExists) {
		t.Fatalf("segundo put na mesma chave: %v", err)
	}
	if _, _, err := l.Put(context.Background(), Key(uuid.New(), uuid.New()), bytes.NewReader(data), 3); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("maior que o declarado: %v", err)
	}
	for _, bad := range []string{"../x", "a/b", key + "/../../etc", strings.ToUpper(key)} {
		if _, _, err := l.Put(context.Background(), bad, bytes.NewReader(data), 100); err == nil {
			t.Fatalf("chave inválida aceita: %q", bad)
		}
	}
}

func TestSignerRejectsTamperExpiryAndPurpose(t *testing.T) {
	s := NewSigner(bytes.Repeat([]byte{7}, 32))
	now := time.Now()
	c := Claims{Purpose: PurposeUpload, TenantID: uuid.New(), UserID: uuid.New(), DocumentID: uuid.New(), Expires: now.Add(time.Minute)}
	tok := s.Sign(c)
	got, err := s.Verify(tok, PurposeUpload, now)
	if err != nil || got.DocumentID != c.DocumentID || got.TenantID != c.TenantID {
		t.Fatalf("verify: %+v %v", got, err)
	}
	if _, err := s.Verify(tok, PurposeDownload, now); err == nil {
		t.Fatal("propósito trocado aceito")
	}
	if _, err := s.Verify(tok, PurposeUpload, now.Add(2*time.Minute)); err == nil {
		t.Fatal("link vencido aceito")
	}
	raw, _ := base64.RawURLEncoding.DecodeString(tok)
	raw[40] ^= 1
	if _, err := s.Verify(base64.RawURLEncoding.EncodeToString(raw), PurposeUpload, now); err == nil {
		t.Fatal("link adulterado aceito")
	}
	if _, err := NewSigner(bytes.Repeat([]byte{8}, 32)).Verify(tok, PurposeUpload, now); err == nil {
		t.Fatal("link de outra chave aceito")
	}
}

func TestMagicBytesAndDevScanner(t *testing.T) {
	if !MatchesType("application/pdf", []byte("%PDF-1.7")) || MatchesType("application/pdf", []byte("<html>")) {
		t.Fatal("pdf")
	}
	if !MatchesType("image/png", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0}) || MatchesType("image/svg+xml", []byte("<svg")) {
		t.Fatal("png/svg")
	}
	clean, _, _ := DevScanner{}.Scan(context.Background(), bytes.NewReader(append([]byte("%PDF-1.4 "), eicar...)))
	if clean {
		t.Fatal("assinatura EICAR passou")
	}
}

func TestLoadRuntimeFailsClosedInProduction(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	rt, err := LoadRuntime(env(map[string]string{}))
	if err != nil || rt.Enabled {
		t.Fatalf("sem driver: documentos desligados, sem erro: %+v %v", rt, err)
	}
	_, err = LoadRuntime(env(map[string]string{"APP_ENV": "production", "STORAGE_DRIVER": "local", "STORAGE_LOCAL_DIR": "x",
		"STORAGE_SIGNING_KEY": key, "DOCUMENT_SCANNER": "dev"}))
	if err == nil || !strings.Contains(err.Error(), "STORAGE_DRIVER=local") || !strings.Contains(err.Error(), "DOCUMENT_SCANNER=dev") {
		t.Fatalf("produção com driver local e varredura dev deveria recusar: %v", err)
	}
	rt, err = LoadRuntime(env(map[string]string{"APP_ENV": "development", "STORAGE_DRIVER": "local", "STORAGE_LOCAL_DIR": "x",
		"STORAGE_SIGNING_KEY": key, "DOCUMENT_SCANNER": "dev"}))
	if err != nil || !rt.Enabled {
		t.Fatalf("desenvolvimento: %v", err)
	}
	if _, err := LoadRuntime(env(map[string]string{"STORAGE_DRIVER": "local", "STORAGE_LOCAL_DIR": "x", "DOCUMENT_SCANNER": "dev"})); err == nil {
		t.Fatal("sem chave de assinatura aceito")
	}
}
