// Package database concentra o acesso transacional ao PostgreSQL com contexto de tenant.
//
// Regra (docs/adr/0003): tabelas com tenant só são acessadas por InTenantTx. O tenant vem da sessão
// resolvida no backend, nunca de um campo enviado pelo navegador. O contexto é gravado com
// set_config(..., true), que vale só para a transação atual; a conexão volta ao pool sem tenant.
package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
)

// ErrMissingContext indica chamada sem tenant ou usuário: falha antes de abrir a transação.
var ErrMissingContext = errors.New("database: tenant ou usuário ausente no contexto da transação")

// TxFunc recebe as consultas SQLC já ligadas à transação e a própria transação para SQL pontual.
type TxFunc func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error

// InTenantTx executa fn numa transação com app.tenant_id e app.user_id definidos.
// userID pode ser uuid.Nil para rotinas de sistema (jobs), que devem revalidar a autorização por conta própria.
func InTenantTx(ctx context.Context, pool *pgxpool.Pool, tenantID, userID uuid.UUID, fn TxFunc) error {
	if tenantID == uuid.Nil {
		return ErrMissingContext
	}
	return run(ctx, pool, pgx.TxOptions{}, tenantID, userID, fn)
}

// InTenantSnapshotTx é InTenantTx somente leitura e em REPEATABLE READ: todas as consultas veem o mesmo retrato do
// banco (exportação, docs/adr/0028). Nada pode ser gravado dentro dela.
func InTenantSnapshotTx(ctx context.Context, pool *pgxpool.Pool, tenantID, userID uuid.UUID, fn TxFunc) error {
	if tenantID == uuid.Nil {
		return ErrMissingContext
	}
	return run(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, tenantID, userID, fn)
}

// InUserTx executa fn com app.user_id e sem tenant: login, criação de sessão e escolha de empresa.
func InUserTx(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, fn TxFunc) error {
	if userID == uuid.Nil {
		return ErrMissingContext
	}
	return run(ctx, pool, pgx.TxOptions{}, uuid.Nil, userID, fn)
}

// InAnonymousTx executa fn sem tenant nem usuário. Só enxerga o que as funções auth_* expõem
// (ex.: resolver sessão a partir do hash do token); qualquer tabela com RLS devolve zero linhas.
func InAnonymousTx(ctx context.Context, pool *pgxpool.Pool, fn TxFunc) error {
	return run(ctx, pool, pgx.TxOptions{}, uuid.Nil, uuid.Nil, fn)
}

func run(ctx context.Context, pool *pgxpool.Pool, opts pgx.TxOptions, tenantID, userID uuid.UUID, fn TxFunc) error {
	return pgx.BeginTxFunc(ctx, pool, opts, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)",
			uuidOrEmpty(tenantID), uuidOrEmpty(userID),
		); err != nil {
			return fmt.Errorf("database: definir contexto da transação: %w", err)
		}
		return fn(ctx, dbgen.New(tx), tx)
	})
}

func uuidOrEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}
