# ADR 0001 — Decisões aprovadas herdadas da Especificação Técnica v1.0

- **Data:** 2026-11-26
- **Status:** Aceita (decisões do proprietário)
- **Fonte:** `especificacao_tecnica_integradoras_solares_v1.pdf`, §0.1 e §17.

## Contexto
A Especificação Técnica v1.0 registra 22 decisões já aprovadas pelo proprietário. Este ADR só as referencia
para que o repositório tenha um ponto único de consulta; ele não as altera.

## Decisões (resumo)
| ID | Decisão | Estado |
|---|---|---|
| ADR-001 | Backend integral em Go | Aprovada |
| ADR-002 | Frontend Vue 3 + TypeScript | Aprovada |
| ADR-003 | Vite SPA | Aprovada |
| ADR-004 | PostgreSQL | Aprovada; major de produção adiada |
| ADR-005 | SQLC + PGX v5 | Aprovada |
| ADR-006 | Chi + net/http | Aprovada |
| ADR-007 | Goose para schema de negócio | Aprovada |
| ADR-008 | Sessão server-side + cookie | Aprovada |
| ADR-009 | Banco/schema compartilhado + tenant_id + RLS | Aprovada |
| ADR-010 | RBAC granular e escopo | Aprovada |
| ADR-011 | Pinia + TanStack Vue Query | Aprovada |
| ADR-012 | Tailwind + shadcn-vue + Reka UI | Aprovada |
| ADR-013 | River para jobs (driver riverpgxv5) | Aprovada |
| ADR-014 | OpenAPI contract-first (3.1.1 recomendada) | Aprovada |
| ADR-015 | SSE servidor → navegador | Aprovada |
| ADR-016 | Object Storage compatível com S3 | Aprovada; provedor adiado |
| ADR-017 | Playwright E2E; Vitest complementar | Aprovada |
| ADR-018 | Monólito modular | Mantida |
| ADR-019 | PWA online-first sem storage privado persistente | Mantida |
| ADR-020 | Sem MFA no login de clientes no MVP | Risco residual aceito temporariamente |
| ADR-021 | Desenvolvimento sem entrevistas/pilotos obrigatórios | Risco comercial permanece |
| ADR-022 | Hospedagem e orçamento fora da etapa atual | Adiado |

## Consequências
Qualquer mudança nessas decisões exige novo ADR com motivo, impacto, opções e aprovação do proprietário.
