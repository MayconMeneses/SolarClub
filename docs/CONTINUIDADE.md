# Relatório de continuidade — sessão 2026-11-26

> Não substitui os documentos oficiais, os ADRs nem os testes. Antes de retomar, inspecione o repositório real.

## 1. Diagnóstico da Fase 0 (auditoria)

### Documentos
| Documento | Situação |
|---|---|
| Especificação Técnica v1.0 (PDF) | **Lido integralmente** (22 páginas, `Downloads/especificacao_tecnica_integradoras_solares_v1.pdf`). Não havia versão `.md`. |
| Pacote de Especificação do MVP v1.0 | **Ausente** |
| `openapi_v1_initial_integradoras_solares.yaml` | **Ausente** |
| Plano Diretor v6.0 | **Ausente** |
| Relatório de Continuidade v7.0 | **Ausente** |
| Relatório SolarClaim | **Ausente** |

Busca feita em Downloads, Área de Trabalho, Documentos e no perfil do usuário (profundidade 6, por nome).
Decisão do proprietário (2026-11-26): seguir só o Release 0 → ADR 0005.

### Conflitos identificados
1. **Hierarquia × disponibilidade:** o Pacote MVP (posição 2) prevalece sobre a Especificação (posição 3), mas não
   foi entregue. Impacto: CRM, propostas, projetos e matriz RBAC detalhada não podem ser modelados sem suposição.
   Tratamento: ADR 0005.
2. **Especificação §16:** "a arquitetura não deve virar código de produção antes de os módulos que iniciam o
   desenvolvimento terem critérios de aceite claros". O Release 0 tem critérios na própria especificação (§13.4,
   gate do Release 0); os módulos de negócio não. Tratamento: parar no Release 0.
3. **Árvore de diretórios:** prompt × Especificação §3.2. Prevaleceu a Especificação (ADR 0002).
4. **`auth_sessions.expires_at` (§10.4) × expiração por inatividade e absoluta (prompt §9.1):** dois prazos (ADR 0005, H2).

### Ferramentas
- Disponíveis e usadas: Go 1.27.4 (toolchain baixado), Git 2.55, Python, PostgreSQL 18.7 portátil (instalado nesta
  sessão, com autorização), advisor (consultado antes de começar).
- Indisponíveis nesta sessão: context7 (MCP não conectou; versões conferidas no proxy do Go e em go.dev/postgresql.org),
  shadcn MCP (timeout), `gh` CLI (não instalado), Docker Desktop (só o CLI, sem daemon), GitHub MCP sem repositório
  remoto do projeto.
- sqlc com cgo não linka com o TDM-GCC 10.3 instalado (`__stack_chk_fail`); usar `CGO_ENABLED=0 go tool sqlc`
  (parser wasm). `go test -race` funciona com o mesmo gcc.
- Skills: nenhuma skill foi carregada nesta sessão. As regras globais do proprietário (engenharia, validação
  empírica) e o advisor (duas consultas: antes de começar e antes de concluir) orientaram o trabalho.
  Busca de novas skills no GitHub: não feita. Recomendado carregar `database` e `security` na revisão da Fase 2.

### Repositório
Pasta vazia no início; sem Git, sem remoto. `git init` local feito nesta sessão (branch `main`). Nenhum push.

## 2. O que foi entregue (Fase 1 — fundação de dados)
- Migrations Goose 00001–00006: identidade, tenancy, sessões, RBAC, seeds, auditoria append-only, outbox,
  par provisório customers/contacts e (00006) correção de segurança: a sessão só entrega o tenant se o membership
  e o tenant continuarem ativos — achado da revisão final, antes disso um membro suspenso manteria acesso. FKs compostas, `UNIQUE (tenant_id, id)`, índices mínimos.
- RLS em todas as tabelas (exceto o catálogo `permissions`), FORCE nas tabelas de empresa (exceções: ADR 0004).
- Papéis `solar_owner` / `app_runtime` / `solar_app` (ADR 0003); funções `SECURITY DEFINER` para login e sessão.
- SQLC + PGX v5 com código gerado em `db/generated/dbgen`; `database.InTenantTx` / `InUserTx` / `InAnonymousTx`.
- `cmd/migrate` (up/down/status) com Goose via `pgx/v5/stdlib`.
- 14 testes de integração de topo + 15 subtestes, contra PostgreSQL real com o papel de execução, em 4 arquivos por assunto.
- Docs: ADR 0001–0005, ERD, matriz RBAC, runbook de banco/testes, README, CI (não executado).

## 3. Evidências (comandos realmente executados)
| Gate | Resultado | Evidência |
|---|---|---|
| Migrations up em banco limpo, down até 0, up de novo | **PASS** | `TestMain` (`resetAndMigrate`) a cada execução |
| Migrations em `solar_dev` via `go run ./cmd/migrate up` e `status` | **PASS** | 00001–00005 aplicadas; depois upgrade para 00006 sobre o banco já migrado (com seeds) |
| Sessão perde o tenant quando o membership é suspenso ou não existe | **PASS** | `TestSessionDropsTenantWhenMembershipNotActive`; falha sem a 00006 (verificado) |
| Renovação por inatividade não ultrapassa o prazo absoluto | **PASS** | `TestSessionIdleRenewalCannotExceedAbsoluteDeadline` (CHECK 23514) |
| SQLC sem divergência e `sqlc vet` | **PASS** | `go tool sqlc generate` + `git diff --exit-code -- db/generated`; `go tool sqlc vet` |
| Papel de execução sem superuser/BYPASSRLS/ownership | **PASS** | `TestRuntimeRoleIsNotPrivileged` |
| RLS habilitada + FORCE onde exigido | **PASS** | `TestEveryTableHasRowLevelSecurity` |
| Tenant A × B: ler, listar/exportar, alterar, excluir, gravar com tenant alheio, mover registro | **PASS** | `TestCrossTenantIsolation` |
| FKs compostas bloqueiam referência entre tenants | **PASS** | subtestes de `TestCrossTenantIsolation` |
| Job/rotina sem contexto não vê nem grava | **PASS** | `TestNoTenantContextSeesNothing` |
| Conexão reciclada do pool não vaza tenant (mesmo PID) | **PASS** | `TestPooledConnectionDoesNotLeakTenant` |
| Auditoria append-only (papel de execução e dono) | **PASS** | `TestAuditEventsAreAppendOnly` |
| Hash de senha só pela função de login | **PASS** | `TestPasswordHashOnlyThroughLoginFunction` |
| Sessão: escopo por usuário, expiração por inatividade, revogação | **PASS** | `TestSessionsAreScopedAndExpire` |
| Catálogo de sistema somente leitura para o runtime | **PASS** | `TestSystemCatalogIsReadOnlyForRuntime` |
| Vendedor sem custo/margem e sem gestão de membros | **PASS** | `TestEffectivePermissionsFollowSeedMatrix` |
| Concorrência otimista (versão) | **PASS** | `TestOptimisticVersionRejectsStaleUpdate` |
| Sensibilidade dos testes (mutação: política `USING (true)`) | **PASS** | 3 testes falharam como esperado; migration restaurada |
| `gofmt`, `go vet`, `go test -race` | **PASS** | executados em 2026-11-26 |
| CI GitHub Actions | **NOT_RUN** | sem remoto |
| Migrations sobre banco com dados de negócio anteriores | **NOT_RUN** | 00006 subiu sobre banco com seeds, mas sem dados de tenant; repetir quando houver migration que altere tabela de negócio |
| Expiração absoluta por relógio (sessão viva até o prazo absoluto) | **NOT_RUN** | o CHECK impede renovação além do prazo; falta teste com relógio controlado |
| Prestador externo em projeto não atribuído | **NOT_RUN** | não existem tabelas de projetos/tarefas (depende do Pacote MVP) |
| Cliente final em instalação alheia | **NOT_RUN** | não existem tabelas de instalações (portal é P1) |

Comandos: `.\scripts\dev-db.ps1 init`, `.\scripts\test-db.ps1`, `go test -race -count=1 -v ./internal/platform/database/`,
`CGO_ENABLED=0 go tool sqlc generate`, `go vet ./...`, `gofmt -l .`, `go run ./cmd/migrate up|status`.

## 4. Pendências e riscos
- **Bloqueio de produto:** Pacote MVP e OpenAPI oficiais. Sem eles, Fases 4–7 não começam (ADR 0005).
- Fase 2 precisa: tabela `security_events` (falhas de login sem tenant), função de claim do outbox entre tenants
  para o worker, CSRF por sessão, rate limit, Argon2id (biblioteca a escolher em ADR), migrator do River.
- `role_assignments.scope_id` polimórfico sem FK até existirem equipes/projetos.
- RLS não protege contra aplicação comprometida (ADR 0003); autorização por grant no backend é obrigatória.
- Checksum do zip do PostgreSQL não conferido contra fonte oficial (ADR 0002).
- Risco comercial (demanda/preço) permanece documentado, não bloqueia engenharia (ADR-021).

## 5. Backlog imediato
1. Fase 2: `cmd/api` com Chi, config, logging estruturado, health `/health/live` e `/health/ready`, shutdown gracioso.
2. Sessão: login/logout/sessão com cookie `__Host-`, CSRF, Argon2id, rate limit, eventos de segurança.
3. Autorização: avaliador de permissões (deny by default) sobre `ListEffectivePermissions` + auditoria de negação.
4. Outbox → SSE e River (migrator próprio, worker separado).
5. OpenAPI 3.1.1 inicial para auth/tenant/members (contract-first) e geradores (ADR de bootstrap).
6. Teste de expiração absoluta com relógio controlado; teste de migration sobre dados de tenant existentes.

## 6. Prompt de retomada
```
Retome o projeto da plataforma SaaS para integradoras solares em a pasta local do repositório.
Use o PROMPT MASTER anterior como instrução principal. Antes de tudo:
1) leia README.md, docs/CONTINUIDADE.md e docs/adr/0001..0005;
2) rode `git log --oneline` e `git status`, depois `.\scripts\dev-db.ps1 start` e `.\scripts\test-db.ps1`
   e confirme que todos os testes passam (REQUIRE_DB=1);
3) verifique se chegaram o Pacote de Especificação do MVP e o OpenAPI oficial (procure .md/.yaml na pasta do
   projeto e em Downloads). Se chegaram, compare com as migrations 00001–00006 e registre divergências em ADR
   antes de modelar CRM/propostas/projetos.
Próxima entrega: Fase 2 (fundação do backend) conforme a seção 5 do relatório de continuidade.
Não edite migrations já aplicadas; crie migrations novas. Não faça push sem autorização explícita.
```
