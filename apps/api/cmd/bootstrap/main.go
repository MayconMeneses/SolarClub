// Cria uma empresa sintética com o usuário Proprietário. Só para desenvolvimento e teste: dados fictícios.
// A senha vem de BOOTSTRAP_PASSWORD (nunca por argumento, para não ficar no histórico do shell).
//
//	go run ./cmd/bootstrap -tenant "Solar Exemplo" -email owner@exemplo.test -name "Owner Exemplo"
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/authn"
)

func main() {
	tenant := flag.String("tenant", "", "nome da empresa")
	email := flag.String("email", "", "e-mail do proprietário (use domínio .test)")
	name := flag.String("name", "", "nome de exibição do proprietário")
	flag.Parse()
	if err := run(*tenant, *email, *name); err != nil {
		fmt.Fprintln(os.Stderr, "bootstrap:", err)
		os.Exit(1)
	}
}

func run(tenant, email, name string) error {
	if tenant == "" || email == "" || name == "" {
		return fmt.Errorf("informe -tenant, -email e -name")
	}
	password := os.Getenv("BOOTSTRAP_PASSWORD")
	url := os.Getenv("DATABASE_URL")
	if password == "" || url == "" {
		return fmt.Errorf("defina DATABASE_URL e BOOTSTRAP_PASSWORD")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	hasher, err := authn.NewHasher(1)
	if err != nil {
		return err
	}
	res, err := identity.BootstrapTenant(ctx, pool, hasher, tenant, []identity.NewMember{
		{Email: email, DisplayName: name, Password: password, RoleKey: "owner"},
	})
	if err != nil {
		return err
	}
	fmt.Printf("empresa %s criada; proprietário %s\n", res.TenantID, res.UserIDs[0])
	return nil
}
