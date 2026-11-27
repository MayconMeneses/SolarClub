// Package config lê a configuração do processo a partir de variáveis de ambiente.
// Segredos nunca são impressos: String() mostra só o que é seguro.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string        // HTTP_ADDR, padrão 127.0.0.1:8080
	DatabaseURL     string        // DATABASE_URL (papel de execução), obrigatório
	PublicOrigin    string        // PUBLIC_ORIGIN, ex.: https://localhost:8443 — usado na checagem de Origin
	CSRFSecret      []byte        // CSRF_SECRET em base64, ≥ 32 bytes
	SessionIdle     time.Duration // SESSION_IDLE, padrão 30m
	SessionAbsolute time.Duration // SESSION_ABSOLUTE, padrão 12h
	ShutdownTimeout time.Duration // SHUTDOWN_TIMEOUT, padrão 20s
	LogLevel        string        // LOG_LEVEL: debug|info|warn|error, padrão info
	TLSCertFile     string        // TLS_CERT_FILE (opcional, dev)
	TLSKeyFile      string        // TLS_KEY_FILE (opcional, dev)
	HashConcurrency int           // PASSWORD_HASH_CONCURRENCY, padrão 4
	LoginPerIP      int           // LOGIN_LIMIT_PER_IP (por 5 min), padrão 30
	LoginPerEmail   int           // LOGIN_LIMIT_PER_EMAIL (por 15 min), padrão 10
}

// Load lê e valida. Todos os erros são reunidos para o operador corrigir de uma vez.
func Load(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var errs []error
	c := Config{
		HTTPAddr:     orDefault(getenv("HTTP_ADDR"), "127.0.0.1:8080"),
		DatabaseURL:  getenv("DATABASE_URL"),
		PublicOrigin: strings.TrimRight(getenv("PUBLIC_ORIGIN"), "/"),
		LogLevel:     orDefault(getenv("LOG_LEVEL"), "info"),
		TLSCertFile:  getenv("TLS_CERT_FILE"),
		TLSKeyFile:   getenv("TLS_KEY_FILE"),
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL obrigatória"))
	}
	if u, err := url.Parse(c.PublicOrigin); c.PublicOrigin == "" || err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
		errs = append(errs, errors.New("PUBLIC_ORIGIN obrigatória no formato esquema://host[:porta]"))
	}
	if secret, err := base64.StdEncoding.DecodeString(getenv("CSRF_SECRET")); err != nil || len(secret) < 32 {
		errs = append(errs, errors.New("CSRF_SECRET obrigatória: base64 de pelo menos 32 bytes aleatórios"))
	} else {
		c.CSRFSecret = secret
	}
	c.SessionIdle = duration(getenv, "SESSION_IDLE", 30*time.Minute, &errs)
	c.SessionAbsolute = duration(getenv, "SESSION_ABSOLUTE", 12*time.Hour, &errs)
	c.ShutdownTimeout = duration(getenv, "SHUTDOWN_TIMEOUT", 20*time.Second, &errs)
	if c.SessionIdle < time.Minute || c.SessionIdle > c.SessionAbsolute {
		errs = append(errs, errors.New("SESSION_IDLE deve ser ≥ 1m e ≤ SESSION_ABSOLUTE"))
	}
	if c.SessionAbsolute > 7*24*time.Hour {
		errs = append(errs, errors.New("SESSION_ABSOLUTE não pode passar de 7 dias"))
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("LOG_LEVEL inválido: %q", c.LogLevel))
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		errs = append(errs, errors.New("TLS_CERT_FILE e TLS_KEY_FILE vão juntos"))
	}
	c.HashConcurrency = 4
	if v := getenv("PASSWORD_HASH_CONCURRENCY"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 64 {
			errs = append(errs, errors.New("PASSWORD_HASH_CONCURRENCY entre 1 e 64"))
		} else {
			c.HashConcurrency = n
		}
	}
	c.LoginPerIP = intIn(getenv, "LOGIN_LIMIT_PER_IP", 30, 1, 10_000, &errs)
	c.LoginPerEmail = intIn(getenv, "LOGIN_LIMIT_PER_EMAIL", 10, 1, 1_000, &errs)
	return c, errors.Join(errs...)
}

func intIn(getenv func(string) string, key string, d, lo, hi int, errs *[]error) int {
	v := getenv(key)
	if v == "" {
		return d
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		*errs = append(*errs, fmt.Errorf("%s entre %d e %d", key, lo, hi))
		return d
	}
	return n
}

// String é seguro para log: omite URL do banco e segredo CSRF.
func (c Config) String() string {
	return fmt.Sprintf("addr=%s origin=%s idle=%s absolute=%s tls=%v log=%s", c.HTTPAddr, c.PublicOrigin,
		c.SessionIdle, c.SessionAbsolute, c.TLSCertFile != "", c.LogLevel)
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func duration(getenv func(string) string, key string, d time.Duration, errs *[]error) time.Duration {
	v := getenv(key)
	if v == "" {
		return d
	}
	parsed, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s inválida: %q", key, v))
		return d
	}
	return parsed
}
