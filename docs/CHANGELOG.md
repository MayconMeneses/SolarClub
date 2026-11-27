# Histórico de mudanças

## 2026-11-27 — Fase 3: fundação do frontend
- `apps/web`: Vue 3, Vite, TS 5.9.3, Pinia, TanStack Query, Tailwind v4, Reka UI, cliente tipado do contrato.
- Telas: entrada, escolha de empresa, layout, início, membros, 404. Tokens com contraste AA testado.
- Vitest (48) e Playwright E2E em Chromium, Firefox, WebKit e celular (32) sobre build de produção em HTTPS local.
- Backend: limites de login configuráveis, `cmd/seed-e2e`; `dev-db.ps1 start` sem travar. ADR 0008.

## 2026-11-26 — Fase 2: fundação do backend
- Contrato OpenAPI 3.1.1 (`contracts/openapi/v1/openapi.yaml`): health, login, sessão, logout, empresas, membros.
- Tipos gerados com oapi-codegen v2.8.2; validação de respostas reais e paridade de rotas nos testes (ADR 0006).
- `cmd/api` (Chi, config por ambiente, slog JSON, timeouts, shutdown gracioso), `cmd/bootstrap` (empresa sintética).
- Sessão por cookie `__Host-session`, CSRF em três camadas, Argon2id, limite de tentativas, anti-enumeração (ADR 0007).
- Autorização negando por padrão com auditoria de negação; revogação de membros.
- Migration 00007 `security_events`.

## 2026-11-26 — Fase 1: fundação de dados do Release 0
- Repositório inicial (layout da Especificação Técnica §3.2), módulo Go `integradoras/api`, toolchain Go 1.27.4.
- Migrations 00001–00005: identidade, tenancy, sessões, RBAC + seeds, auditoria append-only, outbox, clientes provisórios.
- RLS com papéis separados e contexto por transação; funções SECURITY DEFINER de login/sessão.
- SQLC (pgx/v5) e `database.InTenantTx`; `cmd/migrate`.
- Testes de integração de isolamento A/B, sessão, pool, auditoria e RBAC contra PostgreSQL 18.7.
- ADRs 0001–0005, ERD, matriz RBAC, runbook, CI (não executado).
- Migration 00006: sessão só entrega tenant com membership e tenant ativos (achado da revisão final), com testes.
- Testes divididos por assunto (isolamento, autenticação, RBAC/auditoria).
