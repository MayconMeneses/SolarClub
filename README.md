# Plataforma SaaS para integradoras solares

Nome comercial ainda não definido ("SolarClaim" é só codinome histórico). Monólito modular multi-tenant:
Go (Chi, PGX v5, SQLC, Goose, River) + Vue 3 (Fase 3) + PostgreSQL com RLS.

**Estado atual:** Fases 1 e 2 do Release 0 — fundação de dados (tenancy, RBAC, RLS, auditoria, outbox) e do backend
(API Chi com sessão por cookie, CSRF, autorização, contrato OpenAPI 3.1.1) e Fase 3 (frontend Vue com E2E), mais River, outbox e tempo real (SSE), e Fase 4 **provisória** (cliente →
lead → proposta com versões imutáveis → aceite cria projeto; ADR 0011, sem o Pacote MVP).
Detalhes e próximos passos em [docs/CONTINUIDADE.md](docs/CONTINUIDADE.md).

## Estrutura
| Caminho | Conteúdo |
|---|---|
| `apps/api` | Módulo Go (`integradoras/api`) |
| `apps/api/db/migrations` | Migrations Goose do schema de negócio (fonte da verdade do banco) |
| `apps/api/db/queries` | SQL fonte do SQLC |
| `apps/api/db/generated/dbgen` | Código gerado pelo SQLC — não editar |
| `apps/api/internal/platform/database` | Transação com contexto de tenant (`InTenantTx`) e testes de isolamento |
| `apps/api/cmd/migrate` | Comando controlado de migrations |
| `contracts/openapi/v1` | Contrato OpenAPI 3.1.1 da API (fonte; o arquivo oficial do proprietário ainda não foi entregue) |
| `apps/web` | Frontend Vue 3 (Vite, Pinia, TanStack Query, Tailwind, Reka UI) |
| `apps/api/cmd/api` | Processo HTTP |
| `apps/api/cmd/worker` | Processo de jobs (River): limpeza periódica de sessões |
| `apps/api/cmd/bootstrap` | Cria empresa sintética (dev/teste, sem HTTP) |
| `apps/api/internal/app` | Montagem do router e testes HTTP de integração/contrato |
| `apps/api/internal/modules/identity` | Login, sessão, empresas, membros |
| `apps/api/internal/platform/{authn,authorization,audit,httpserver,config}` | Infraestrutura compartilhada |
| `apps/api/internal/platform/{events,jobs}` | Tempo real (SSE a partir do outbox) e jobs (River) |
| `docs/adr` | Registro de decisões |
| `docs/architecture` | ERD, matriz RBAC |
| `docs/runbooks` | Procedimentos (banco local, testes) |
| `scripts` | Bootstrap do banco local e execução de testes |

## Começar
Pré-requisitos: Go 1.27 (o toolchain 1.27.4 é baixado automaticamente) e PostgreSQL 18.x portátil.
Passo a passo em [docs/runbooks/testes-banco.md](docs/runbooks/testes-banco.md) e [docs/runbooks/api-local.md](docs/runbooks/api-local.md).

```powershell
.\scripts\dev-db.ps1 init
```

```powershell
.\scripts\test-db.ps1
```

## Regras que não podem ser quebradas
- Tabela com `tenant_id` só é acessada por `database.InTenantTx`; o tenant vem da sessão, nunca do request.
- A aplicação conecta como `solar_app` (sem superuser, sem BYPASSRLS, sem ser dono de tabela).
- Migrations antigas já aplicadas não são editadas; mudanças vão em migration nova.
- Sem dados reais de clientes: só dados sintéticos até os gates de segurança do Release 4.
