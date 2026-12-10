// Cria a empresa sintética de demonstração local ("Solar Demonstração") com um usuário por papel principal.
// A senha de todos vem de SEED_PASSWORD (gerada pelo scripts/demo.ps1, nunca versionada). Só desenvolvimento,
// banco solar_demo, dados fictícios (o resto da história vem de scripts/demo-data.mjs). Rodar de novo com a empresa já criada não muda nada.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-demo:", err)
		os.Exit(1)
	}
}

func run() error {
	password, url := os.Getenv("SEED_PASSWORD"), os.Getenv("DATABASE_URL")
	if len(password) < 12 || url == "" {
		return fmt.Errorf("defina DATABASE_URL e SEED_PASSWORD (12+ caracteres)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	hasher, err := authn.NewHasher(4)
	if err != nil {
		return err
	}
	_, err = identity.BootstrapTenant(ctx, pool, hasher, "Solar Demonstração", []identity.NewMember{
		{Email: "proprietaria@demo.test", DisplayName: "Ana Proprietária", Password: password, RoleKey: "owner"},
		{Email: "vendedor@demo.test", DisplayName: "Vitor Vendedor", Password: password, RoleKey: "seller"},
		{Email: "engenharia@demo.test", DisplayName: "Eva Engenharia", Password: password, RoleKey: "engineering"},
		{Email: "financeiro@demo.test", DisplayName: "Fábio Financeiro", Password: password, RoleKey: "finance"},
		{Email: "posvenda@demo.test", DisplayName: "Paula Pós-venda", Password: password, RoleKey: "after_sales"},
		{Email: "tecnico@demo.test", DisplayName: "Tiago Técnico", Password: password, RoleKey: "internal_technician"},
	})
	if err != nil && (strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "23505")) {
		fmt.Println("empresa de demonstração já existe; nada mudou")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Println("empresa de demonstração criada")
	return nil
}
