// Cria o cenário sintético dos testes E2E e imprime JSON com e-mails e IDs (nunca a senha).
// A senha de todos os usuários vem de SEED_PASSWORD. Só para desenvolvimento/teste, banco solar_dev.
//
// Cenário: "Solar Alfa" (proprietário A, vendedor A, uma vendedora "Rita Revogável <projeto>"
// por projeto do Playwright — cada projeto revoga a sua no teste de tempo real) e "Solar Beta" (proprietário B, com o proprietário A
// como vendedor). E-mails únicos por execução para não esbarrar em limites de tentativa.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
)

type output struct {
	TenantA     string            `json:"tenantA"`
	TenantB     string            `json:"tenantB"`
	OwnerA      string            `json:"ownerA"`
	SellerA     string            `json:"sellerA"`
	EngineerA   string            `json:"engineerA"`
	OwnerB      string            `json:"ownerB"`
	Rita        map[string]string `json:"rita"` // projeto do Playwright → e-mail
	TenantAName string            `json:"tenantAName"`
	TenantBName string            `json:"tenantBName"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-e2e:", err)
		os.Exit(1)
	}
}

func run() error {
	password, url := os.Getenv("SEED_PASSWORD"), os.Getenv("DATABASE_URL")
	if password == "" || url == "" {
		return fmt.Errorf("defina DATABASE_URL e SEED_PASSWORD")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	hasher, err := authn.NewHasher(2)
	if err != nil {
		return err
	}
	tag := uuid.NewString()[:8]
	out := output{OwnerA: "owner-a-" + tag + "@exemplo.test", SellerA: "vendedor-a-" + tag + "@exemplo.test", EngineerA: "engenharia-a-" + tag + "@exemplo.test",
		OwnerB: "owner-b-" + tag + "@exemplo.test", Rita: map[string]string{}, TenantAName: "Solar Alfa " + tag, TenantBName: "Solar Beta " + tag}
	members := []identity.NewMember{
		{Email: out.OwnerA, DisplayName: "Ana Proprietária", Password: password, RoleKey: "owner"},
		{Email: out.SellerA, DisplayName: "Vitor Vendedor", Password: password, RoleKey: "seller"},
		{Email: out.EngineerA, DisplayName: "Eva Engenharia", Password: password, RoleKey: "engineering"},
	}
	for _, project := range []string{"chromium", "firefox", "webkit", "mobile"} {
		out.Rita[project] = "rita-" + project + "-" + tag + "@exemplo.test"
		members = append(members, identity.NewMember{Email: out.Rita[project], DisplayName: "Rita Revogável " + project, Password: password, RoleKey: "seller"})
	}
	a, err := identity.BootstrapTenant(ctx, pool, hasher, out.TenantAName, members)
	if err != nil {
		return err
	}
	b, err := identity.BootstrapTenant(ctx, pool, hasher, out.TenantBName, []identity.NewMember{
		{Email: out.OwnerB, DisplayName: "Bruno Proprietário", Password: password, RoleKey: "owner"},
	})
	if err != nil {
		return err
	}
	if _, err := identity.AddExistingUser(ctx, pool, b.TenantID, b.UserIDs[0], a.UserIDs[0], "seller"); err != nil {
		return err
	}
	out.TenantA, out.TenantB = a.TenantID.String(), b.TenantID.String()
	return json.NewEncoder(os.Stdout).Encode(out)
}
