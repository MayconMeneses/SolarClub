package storage

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
)

// Runtime reúne o que a API e o worker precisam para documentos. Enabled=false: rotas de documento respondem 503.
type Runtime struct {
	Enabled bool
	Store   Store
	Signer  Signer
	Scanner Scanner
	MaxSize int64
}

// LoadRuntime lê APP_ENV, STORAGE_DRIVER, STORAGE_LOCAL_DIR, STORAGE_SIGNING_KEY, DOCUMENT_SCANNER e
// DOCUMENT_MAX_BYTES. Em produção recusa o driver local e a varredura de desenvolvimento (fail closed).
func LoadRuntime(getenv func(string) string) (Runtime, error) {
	env := getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	if env != "development" && env != "test" && env != "production" {
		return Runtime{}, fmt.Errorf("APP_ENV inválido: %q", env)
	}
	driver := getenv("STORAGE_DRIVER")
	if driver == "" || driver == "none" {
		return Runtime{}, nil // documentos desligados
	}
	var errs []error
	rt := Runtime{Enabled: true, MaxSize: 20 << 20}
	switch driver {
	case "local":
		if env == "production" {
			errs = append(errs, errors.New("STORAGE_DRIVER=local é só para desenvolvimento e testes"))
		}
		dir := getenv("STORAGE_LOCAL_DIR")
		if dir == "" {
			errs = append(errs, errors.New("STORAGE_LOCAL_DIR obrigatória com STORAGE_DRIVER=local"))
		}
		rt.Store = Local{Dir: dir}
	case "s3":
		errs = append(errs, errors.New("STORAGE_DRIVER=s3 ainda não implementado: depende da escolha do provedor (ADR 0013)"))
	default:
		errs = append(errs, fmt.Errorf("STORAGE_DRIVER inválido: %q", driver))
	}
	if key, err := base64.StdEncoding.DecodeString(getenv("STORAGE_SIGNING_KEY")); err != nil || len(key) < 32 {
		errs = append(errs, errors.New("STORAGE_SIGNING_KEY obrigatória: base64 de pelo menos 32 bytes aleatórios"))
	} else {
		rt.Signer = NewSigner(key)
	}
	switch getenv("DOCUMENT_SCANNER") {
	case "dev":
		if env == "production" {
			errs = append(errs, errors.New("DOCUMENT_SCANNER=dev não é antivírus e não vale em produção"))
		}
		rt.Scanner = DevScanner{}
	case "":
		errs = append(errs, errors.New("DOCUMENT_SCANNER obrigatório com documentos ligados (dev, ou o provedor de produção)"))
	default:
		errs = append(errs, fmt.Errorf("DOCUMENT_SCANNER inválido: %q", getenv("DOCUMENT_SCANNER")))
	}
	if v := getenv("DOCUMENT_MAX_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1024 || n > 100<<20 {
			errs = append(errs, errors.New("DOCUMENT_MAX_BYTES entre 1024 e 104857600"))
		} else {
			rt.MaxSize = n
		}
	}
	if len(errs) > 0 {
		return Runtime{}, errors.Join(errs...)
	}
	return rt, nil
}
