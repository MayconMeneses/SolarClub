package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

const secret = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // 32 bytes em base64 (fictício)

func TestLoadValid(t *testing.T) {
	c, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://app:segredo-ficticio@localhost/db", "PUBLIC_ORIGIN": "https://localhost:8443/", "CSRF_SECRET": secret,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicOrigin != "https://localhost:8443" || c.SessionIdle.Minutes() != 30 || c.HashConcurrency != 4 ||
		c.LoginPerIP != 30 || c.LoginPerEmail != 10 {
		t.Fatalf("padrões errados: %+v", c)
	}
	if s := c.String(); strings.Contains(s, "segredo-ficticio") || strings.Contains(s, secret) {
		t.Fatalf("String() vazou segredo: %s", s)
	}
}

func TestLoadRejectsUnsafeConfig(t *testing.T) {
	cases := map[string]map[string]string{
		"sem banco":          {"PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret},
		"segredo curto":      {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": "c2hvcnQ="},
		"origem com path":    {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x/app", "CSRF_SECRET": secret},
		"idle > absoluto":    {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret, "SESSION_IDLE": "13h"},
		"absoluto longo":     {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret, "SESSION_ABSOLUTE": "200h", "SESSION_IDLE": "1h"},
		"tls incompleto":     {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret, "TLS_CERT_FILE": "a.pem"},
		"limite por IP zero": {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret, "LOGIN_LIMIT_PER_IP": "0"},
		"nível de log":       {"DATABASE_URL": "x", "PUBLIC_ORIGIN": "https://x", "CSRF_SECRET": secret, "LOG_LEVEL": "verbose"},
	}
	for name, m := range cases {
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%s: configuração insegura aceita", name)
		}
	}
}
