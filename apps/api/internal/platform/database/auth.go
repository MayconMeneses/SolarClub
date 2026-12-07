package database

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Chamadas às funções SECURITY DEFINER de autenticação (docs/adr/0004).
// Ficam fora do SQLC porque ele não infere as colunas de funções RETURNS TABLE;
// o scan é posicional e explícito, coberto pelos testes de integração.

// LoginRecord é o mínimo para verificar a senha no backend.
type LoginRecord struct {
	UserID       uuid.UUID
	PasswordHash *string
	Status       string
}

// FindLogin busca o usuário pelo e-mail normalizado. Sem usuário → pgx.ErrNoRows.
func FindLogin(ctx context.Context, tx pgx.Tx, emailNormalized string) (LoginRecord, error) {
	var r LoginRecord
	err := tx.QueryRow(ctx, "SELECT user_id, password_hash, status FROM auth_find_login($1)", emailNormalized).
		Scan(&r.UserID, &r.PasswordHash, &r.Status)
	return r, err
}

// ResolvedSession é uma sessão válida no instante da consulta.
type ResolvedSession struct {
	SessionID         uuid.UUID
	UserID            uuid.UUID
	ActiveTenantID    *uuid.UUID
	IdleExpiresAt     time.Time
	AbsoluteExpiresAt time.Time
	// PortalCustomerID: o membership da empresa ativa é conta de portal deste cliente (ADR 0031).
	PortalCustomerID *uuid.UUID
}

// ResolveSession converte o hash do token em sessão. Revogada, expirada ou de usuário inativo → pgx.ErrNoRows.
func ResolveSession(ctx context.Context, tx pgx.Tx, tokenHash []byte) (ResolvedSession, error) {
	var s ResolvedSession
	err := tx.QueryRow(ctx, `SELECT session_id, user_id, active_tenant_id, idle_expires_at, absolute_expires_at, portal_customer_id
		FROM auth_resolve_session($1)`, tokenHash).
		Scan(&s.SessionID, &s.UserID, &s.ActiveTenantID, &s.IdleExpiresAt, &s.AbsoluteExpiresAt, &s.PortalCustomerID)
	return s, err
}

// MyMembership é uma empresa ativa do usuário do contexto.
type MyMembership struct {
	MembershipID uuid.UUID
	TenantID     uuid.UUID
	TenantName   string
	Status       string
}

// ListMyMemberships lista as empresas do usuário definido em app.user_id (use dentro de InUserTx).
func ListMyMemberships(ctx context.Context, tx pgx.Tx) ([]MyMembership, error) {
	rows, err := tx.Query(ctx, "SELECT membership_id, tenant_id, tenant_name, membership_status FROM auth_list_my_memberships()")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyMembership, error) {
		var m MyMembership
		err := r.Scan(&m.MembershipID, &m.TenantID, &m.TenantName, &m.Status)
		return m, err
	})
}
