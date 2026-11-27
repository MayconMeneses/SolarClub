# Histórico de mudanças

## 2026-11-26 — Fase 1: fundação de dados do Release 0
- Repositório inicial (layout da Especificação Técnica §3.2), módulo Go `integradoras/api`, toolchain Go 1.27.4.
- Migrations 00001–00005: identidade, tenancy, sessões, RBAC + seeds, auditoria append-only, outbox, clientes provisórios.
- RLS com papéis separados e contexto por transação; funções SECURITY DEFINER de login/sessão.
- SQLC (pgx/v5) e `database.InTenantTx`; `cmd/migrate`.
- Testes de integração de isolamento A/B, sessão, pool, auditoria e RBAC contra PostgreSQL 18.7.
- ADRs 0001–0005, ERD, matriz RBAC, runbook, CI (não executado).
- Migration 00006: sessão só entrega tenant com membership e tenant ativos (achado da revisão final), com testes.
- Testes divididos por assunto (isolamento, autenticação, RBAC/auditoria).
