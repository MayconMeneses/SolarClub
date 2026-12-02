package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

// newFakeS3 sobe um servidor S3 em memória (gofakes3) e devolve o driver apontado para ele: o mesmo protocolo
// HTTP/SigV4 que o R2 usa, sem conta nem rede externa.
func newFakeS3(t *testing.T, bucket string) (*S3, *httptest.Server) {
	t.Helper()
	backend := s3mem.New()
	if bucket != "" {
		if err := backend.CreateBucket(bucket); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	s, err := NewS3(S3Config{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Insecure: true, Bucket: "docs",
		AccessKey: "chave-ficticia", SecretKey: "segredo-ficticio", TmpDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return s, srv
}

func TestS3PutIsSingleUseLimitedAndHashed(t *testing.T) {
	ctx := context.Background()
	s, _ := newFakeS3(t, "docs")
	if err := s.Check(ctx); err != nil {
		t.Fatalf("bucket existente: %v", err)
	}
	key := Key(uuid.New(), uuid.New())
	data := []byte("%PDF-1.4 sintético para o bucket")
	n, sum, err := s.Put(ctx, key, bytes.NewReader(data), int64(len(data)))
	if err != nil || n != int64(len(data)) || sum != sha256.Sum256(data) {
		t.Fatalf("put: %d %x %v", n, sum, err)
	}
	if _, _, err := s.Put(ctx, key, bytes.NewReader([]byte("outro")), 100); !errors.Is(err, ErrExists) {
		t.Fatalf("segundo put na mesma chave: %v", err)
	}
	big := Key(uuid.New(), uuid.New())
	if _, _, err := s.Put(ctx, big, bytes.NewReader(data), 3); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("maior que o declarado: %v", err)
	}
	// O que passou do limite não pode ter chegado ao bucket.
	if _, err := s.Open(ctx, big); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("objeto grande demais não deveria existir: %v", err)
	}
	r, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	got, _ := io.ReadAll(r)
	r.Close()
	if !bytes.Equal(got, data) {
		t.Fatalf("conteúdo diferente: %q", got)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("delete de novo deve ser seguro: %v", err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("depois de apagar: %v", err)
	}
	for _, bad := range []string{"../x", "a/b", key + "/../../etc", strings.ToUpper(key)} {
		if _, _, err := s.Put(ctx, bad, bytes.NewReader(data), 100); err == nil {
			t.Fatalf("chave inválida aceita: %q", bad)
		}
		if _, err := s.Open(ctx, bad); err == nil {
			t.Fatalf("open com chave inválida: %q", bad)
		}
	}
}

func TestS3CheckFailsWithoutBucket(t *testing.T) {
	s, _ := newFakeS3(t, "")
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("bucket inexistente deveria falhar no início")
	}
	// O Runtime usa a mesma conferência ao iniciar a API e o worker; o driver local não tem o que conferir.
	if err := (Runtime{Enabled: true, Store: s}).Check(context.Background()); err == nil {
		t.Fatal("Runtime.Check deveria falhar sem bucket")
	}
	if err := (Runtime{Enabled: true, Store: Local{Dir: t.TempDir()}}).Check(context.Background()); err != nil {
		t.Fatalf("local: %v", err)
	}
}

func TestLoadRuntimeS3(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	base := map[string]string{"STORAGE_DRIVER": "s3", "STORAGE_SIGNING_KEY": key, "DOCUMENT_SCANNER": "dev",
		"S3_ENDPOINT": "https://conta.r2.cloudflarestorage.com", "S3_BUCKET": "docs",
		"S3_ACCESS_KEY_ID": "chave-ficticia", "S3_SECRET_ACCESS_KEY": "segredo-ficticio"}
	env := func(over map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := over[k]; ok {
				return v
			}
			return base[k]
		}
	}
	rt, err := LoadRuntime(env(nil))
	if err != nil || !rt.Enabled {
		t.Fatalf("configuração válida: %v", err)
	}
	if _, ok := rt.Store.(*S3); !ok {
		t.Fatalf("driver deveria ser S3: %T", rt.Store)
	}
	for name, over := range map[string]map[string]string{
		"sem endpoint":          {"S3_ENDPOINT": ""},
		"endpoint com caminho":  {"S3_ENDPOINT": "https://conta.r2.cloudflarestorage.com/docs"},
		"sem bucket":            {"S3_BUCKET": ""},
		"sem chave":             {"S3_ACCESS_KEY_ID": ""},
		"sem segredo":           {"S3_SECRET_ACCESS_KEY": ""},
		"http em produção":      {"APP_ENV": "production", "S3_ENDPOINT": "http://conta.r2.cloudflarestorage.com", "DOCUMENT_SCANNER": ""},
		"antivírus dev em prod": {"APP_ENV": "production"},
	} {
		if _, err := LoadRuntime(env(over)); err == nil {
			t.Fatalf("%s: deveria recusar", name)
		}
	}
	// Em desenvolvimento, http é aceito (servidor S3 local de teste).
	if _, err := LoadRuntime(env(map[string]string{"S3_ENDPOINT": "http://127.0.0.1:9000"})); err != nil {
		t.Fatalf("http local em desenvolvimento: %v", err)
	}
}
