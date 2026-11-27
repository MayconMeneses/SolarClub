package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // registra o driver "pgx" para database/sql, exigido pelo Goose.
	"github.com/pressly/goose/v3"

	"integradoras/api/db/migrations"
)

// NewMigrator abre uma conexão database/sql (adaptador PGX) com o papel dono do schema.
// Nunca use a URL do papel de execução aqui: ele não tem privilégio de DDL, de propósito.
func NewMigrator(ownerURL string) (*goose.Provider, *sql.DB, error) {
	db, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return nil, nil, fmt.Errorf("migrate: abrir conexão: %w", err)
	}
	sub, err := fs.Sub(migrations.FS, ".")
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, sub)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("migrate: criar provider: %w", err)
	}
	return p, db, nil
}

// MigrateUp aplica todas as migrations pendentes.
func MigrateUp(ctx context.Context, ownerURL string) ([]*goose.MigrationResult, error) {
	p, db, err := NewMigrator(ownerURL)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return p.Up(ctx)
}
