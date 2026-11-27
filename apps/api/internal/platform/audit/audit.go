// Package audit grava a trilha de negócio (audit_events) e os eventos de segurança (security_events).
// Nenhum dos dois recebe PII: só IDs internos, códigos e o request_id.
package audit

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/database"
)

// Event descreve uma ação auditável na empresa do contexto.
type Event struct {
	ActorUserID  uuid.UUID
	Action       string // dominio.objeto.acao
	ResourceType string
	ResourceID   *uuid.UUID
	Outcome      string // success | denied | failure
	Reason       string
	RequestID    string
}

// Record grava dentro da transação de negócio: confirma ou desfaz junto com a alteração.
func Record(ctx context.Context, q *dbgen.Queries, e Event) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = q.InsertAuditEvent(ctx, dbgen.InsertAuditEventParams{
		ID: id, ActorType: "user", ActorUserID: &e.ActorUserID, Action: e.Action, ResourceType: e.ResourceType,
		ResourceID: e.ResourceID, Outcome: e.Outcome, Reason: nonEmpty(e.Reason), RequestID: nonEmpty(e.RequestID),
		Metadata: []byte(`{}`),
	})
	return err
}

// RecordDenied grava a negação em transação própria: a transação da requisição será desfeita
// e levaria o registro junto.
func RecordDenied(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, e Event) error {
	e.Outcome = "denied"
	return database.InTenantTx(ctx, pool, tenantID, e.ActorUserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		return Record(ctx, q, e)
	})
}

// SecurityEvent descreve algo relevante para segurança fora de uma empresa (login, logout, bloqueio).
type SecurityEvent struct {
	Type       string // ex.: auth.login.failure
	Outcome    string
	UserID     *uuid.UUID
	SessionID  *uuid.UUID
	ReasonCode string
	RequestID  string
}

// RecordSecurity grava em transação própria, sem tenant: falha de login também precisa ficar registrada.
func RecordSecurity(ctx context.Context, pool *pgxpool.Pool, e SecurityEvent) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return database.InAnonymousTx(ctx, pool, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		return q.InsertSecurityEvent(ctx, dbgen.InsertSecurityEventParams{ID: id, EventType: e.Type, Outcome: e.Outcome,
			UserID: e.UserID, SessionID: e.SessionID, ReasonCode: nonEmpty(e.ReasonCode), RequestID: nonEmpty(e.RequestID)})
	})
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
