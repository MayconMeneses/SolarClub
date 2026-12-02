package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3 guarda os objetos num bucket privado compatível com S3 (escolhido: Cloudflare R2, docs/adr/0025).
//
// O arquivo é escrito primeiro num temporário local, com o SHA-256 calculado no caminho e o tamanho limitado ao
// declarado; só então sobe para o bucket com tamanho conhecido. Assim o bucket nunca recebe objeto maior que o
// permitido, e o hash é do que foi realmente gravado. Upload é de uso único: chave existente → ErrExists.
type S3 struct {
	client *minio.Client
	bucket string
	tmpDir string
}

// S3Config: endpoint sem esquema (ex.: "<conta>.r2.cloudflarestorage.com"), bucket e credenciais.
type S3Config struct {
	Endpoint, Bucket, Region, AccessKey, SecretKey string
	Insecure                                       bool // só para teste local (http); produção exige https
	TmpDir                                         string
	Transport                                      http.RoundTripper
}

func NewS3(c S3Config) (*S3, error) {
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, errors.New("storage: S3 exige endpoint, bucket e credenciais")
	}
	region := c.Region
	if region == "" {
		region = "auto" // R2
	}
	cl, err := minio.New(c.Endpoint, &minio.Options{
		Creds:     credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure:    !c.Insecure,
		Region:    region,
		Transport: c.Transport,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: cliente S3: %w", err)
	}
	return &S3{client: cl, bucket: c.Bucket, tmpDir: c.TmpDir}, nil
}

// Check confirma que o bucket existe e as credenciais valem (usado ao iniciar).
func (s *S3) Check(ctx context.Context) error {
	ok, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("storage: bucket %q inacessível: %w", s.bucket, err)
	}
	if !ok {
		return fmt.Errorf("storage: bucket %q não existe", s.bucket)
	}
	return nil
}

func (s *S3) Put(ctx context.Context, key string, r io.Reader, max int64) (int64, [32]byte, error) {
	var sum [32]byte
	if !keyRe.MatchString(key) {
		return 0, sum, fmt.Errorf("storage: chave inválida")
	}
	if _, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{}); err == nil {
		return 0, sum, ErrExists
	} else if !isNotFound(err) {
		return 0, sum, err
	}
	tmp, err := os.CreateTemp(s.tmpDir, ".upload-*")
	if err != nil {
		return 0, sum, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, max+1))
	if err != nil {
		return 0, sum, err
	}
	if n > max {
		return 0, sum, ErrTooLarge
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return 0, sum, err
	}
	if _, err := s.client.PutObject(ctx, s.bucket, key, tmp, n, minio.PutObjectOptions{
		ContentType: "application/octet-stream", // o tipo real fica no banco; o bucket nunca serve o arquivo direto
	}); err != nil {
		return 0, sum, err
	}
	copy(sum[:], h.Sum(nil))
	return n, sum, nil
}

func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if !keyRe.MatchString(key) {
		return nil, fmt.Errorf("storage: chave inválida")
	}
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	// GetObject é preguiçoso: o Stat confirma que o objeto existe antes de devolver.
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		if isNotFound(err) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return obj, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	if !keyRe.MatchString(key) {
		return fmt.Errorf("storage: chave inválida")
	}
	err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && !isNotFound(err) {
		return err
	}
	return nil
}

func isNotFound(err error) bool {
	var resp minio.ErrorResponse
	if errors.As(err, &resp) {
		return resp.Code == "NoSuchKey" || resp.StatusCode == http.StatusNotFound
	}
	return false
}

// endpointHost aceita "https://host" ou só "host" e devolve host e se é https.
func endpointHost(raw string) (host string, secure bool, err error) {
	if raw == "" {
		return "", false, errors.New("vazio")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		u, err = url.Parse("https://" + raw)
		if err != nil || u.Host == "" {
			return "", false, fmt.Errorf("endpoint inválido: %q", raw)
		}
	}
	if u.Path != "" && u.Path != "/" {
		return "", false, fmt.Errorf("endpoint não pode ter caminho: %q", raw)
	}
	return u.Host, u.Scheme == "https", nil
}
