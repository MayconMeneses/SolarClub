# Relatório de continuidade — atualizado em 2026-11-26 (fim da Fase 2)

> Não substitui os documentos oficiais, os ADRs nem os testes. Antes de retomar, inspecione o repositório real
> (`git log --oneline`, `git status`) e rode `.\scripts\test-db.ps1`.

## 1. Situação dos documentos oficiais
| Documento | Situação |
|---|---|
| Especificação Técnica v1.0 (PDF, `Downloads/`) | Lido integralmente (22 páginas) |
| Pacote de Especificação do MVP v1.0 | **Ausente** |
| `openapi_v1_initial_integradoras_solares.yaml` | **Ausente** (o contrato do repositório foi escrito a partir da Especificação §8; comparar quando chegar) |
| Plano Diretor v6.0, Relatório de Continuidade v7.0, Relatório SolarClaim | **Ausentes** |

Decisão do proprietário (2026-11-26): seguir só o Release 0 (ADR 0005). Fases 4–7 aguardam o Pacote MVP.

## 2. O que existe
**Fase 1 — dados** (commits `2013587`, `fff3bab`): migrations 00001–00006, RLS com papéis separados, FKs compostas,
seeds RBAC, auditoria append-only, outbox, clientes provisórios, SQLC + `InTenantTx`, `cmd/migrate`.

**Fase 2 — backend** (este ciclo):
- Contrato `contracts/openapi/v1/openapi.yaml` (OAS 3.1.1): `/health/live`, `/health/ready`, `/api/v1/auth/{login,session,logout}`,
  `/api/v1/tenants`, `/api/v1/tenants/current`, `/api/v1/tenants/{tenantId}/select`, `/api/v1/members`,
  `/api/v1/members/{membershipId}/revoke`.
- Tipos gerados (oapi-codegen v2.8.2) e conformidade verificada por teste (ADR 0006).
- `cmd/api`: config validada por ambiente, slog JSON, Chi, timeouts de leitura, prazo por requisição, limite de corpo,
  cabeçalhos de segurança, Problem Details, recuperação de pânico, shutdown gracioso.
- Sessão `__Host-session`, CSRF (Origin + HMAC + JSON), Argon2id com semáforo, anti-enumeração, rate limit,
  `security_events` (00007), autorização negando por padrão com negação auditada, revogação de membros (ADR 0007).
- `cmd/bootstrap`: cria empresa sintética com Proprietário (senha só por variável de ambiente).
- `internal/platform/testdb`: banco de teste compartilhado com advisory lock (pacotes não recriam o schema em paralelo).

## 3. Evidências (comandos executados nesta sessão)
| Gate | Resultado | Evidência |
|---|---|---|
| Testes de banco da Fase 1 (isolamento A/B, pool, RLS, auditoria, sessão, RBAC) | **PASS** | `internal/platform/database` |
| Renovação de sessão limitada ao prazo absoluto e no máximo 1 escrita/min | **PASS** | `TestTouchSessionCapsAtAbsoluteDeadline` |
| Contrato é OAS 3.1.1 válido | **PASS** | `TestContractIsValidOpenAPI` |
| Rotas do servidor = operações do contrato (nos dois sentidos) | **PASS** | `TestRoutesMatchContract` |
| Toda resposta dos testes HTTP conforme o contrato | **PASS** | transporte validador; mutação no contrato gerou 8 violações (verificado) |
| Login/sessão/logout; cookie com `Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, sem `Domain` | **PASS** | `TestLoginSessionLogout` |
| Cookie revogado reaproveitado → 401 | **PASS** | idem |
| Mesma resposta para e-mail inexistente, senha errada, conta bloqueada | **PASS** | `TestLoginDoesNotRevealAccounts` |
| Fixação de sessão | **PASS** | `TestLoginRejectsSessionFixation` |
| Origem alheia, sem Origin, cross-site, CSRF ausente e CSRF de outra sessão → 403 | **PASS** | `TestCrossOriginAndCSRFRejected`, `TestLoginSessionLogout` |
| Força bruta → 429 + `Retry-After` + evento de segurança | **PASS** | `TestLoginRateLimited` |
| 413 corpo grande, 400 campo desconhecido (ex.: `tenant_id` forjado), 415, pânico → 500 genérico, cabeçalhos | **PASS** | `TestRequestHardening` |
| Logs sem senha, token, CSRF ou e-mail | **PASS** | `TestLogsDoNotContainSecrets` + smoke do processo real |
| Troca de empresa: alheia → 404; gira cookie e CSRF; cookie anterior morre | **PASS** | `TestSelectTenantRotatesSession` |
| Vendedor sem `tenant.member.read` → 403 e negação auditada; paginação por cursor | **PASS** | `TestMembersRequirePermissionAndAuditDenial` |
| Revogação: owner e a si mesmo → 409; outra empresa → 404; revogado perde a empresa na sessão | **PASS** | `TestRevokeMemberEndsTheirTenantAccess` |
| Papel atribuído só a um projeto não concede alcance de empresa | **PASS** | `TestProjectScopedAssignmentDoesNotGrantTenantScope`; falha sem a correção (verificado) |
| Troca de papel vale na mesma sessão (§13.4 "reutilizado após mudança de papel") | **PASS** | `TestRoleChangeTakesEffectOnExistingSession` |
| Gerador oapi-codegen determinístico | **PASS** | duas gerações idênticas (`cmp`) |
| Argon2id, parâmetros adulterados, semáforo, política de senha, CSRF, token, limiter concorrente | **PASS** | `internal/platform/authn` |
| Config insegura recusada; `String()` sem segredo | **PASS** | `internal/platform/config` |
| Shutdown gracioso não corta requisição em andamento | **PASS** | `TestRunShutsDownGracefully` |
| Smoke do binário real (`cmd/api` + `cmd/bootstrap` + `curl`): health 200/200, login 200, senha errada 401, origem alheia 403 | **PASS** | executado contra `solar_dev` |
| Migration 00007 sobre `solar_dev` já migrado | **PASS** | `go run ./cmd/migrate up` |
| Código gerado sem diferença (sqlc, oapi-codegen), `gofmt`, `go vet`, `go test -race` | **PASS** | executados |
| CI GitHub Actions | **NOT_RUN** | sem remoto |
| Login com hasher saturado → 503 `busy` | **NOT_RUN** | caminho implementado; sem teste dedicado (exige saturar o semáforo até o prazo) |
| Shutdown gracioso do binário real por sinal | **NOT_RUN** | no Windows o `kill` do bash não entrega SIGTERM; coberto só pelo teste de unidade |
| Prestador externo / cliente final em recurso alheio | **NOT_RUN** | não há tabelas de projetos/instalações |
| Recuperação de senha, verificação de senha vazada, alertas ao usuário | **NOT_RUN** | dependem de provedores adiados (ADR 0007) |

Defeitos encontrados e corrigidos neste ciclo:
- CONFIRMED (no código; não alcançável pela API atual, que não cria atribuições com escopo): `authorization.Load`
  ignorava o escopo da atribuição — administrador de um só projeto teria gestão de membros da empresa inteira.
  Corrigido e coberto por teste.
- Erros de gravação de `security_events` eram descartados; agora vão para o log com `request_id`.
- No harness de teste: `httptest.Server.Client()` devolve sempre o mesmo cliente, e os
"navegadores" de teste compartilhavam o cookie jar (falso positivo/negativo). Corrigido antes do resultado acima.

## 4. Skills, MCPs e ferramentas usados
- Skills carregadas: `security` e `api-design` (antes da camada de autenticação). Advisor consultado antes da Fase 2
  e na revisão final (apontou o defeito de escopo e a contagem errada da mutação).
- MCPs: nenhum útil disponível para esta etapa (context7 e shadcn não conectaram; GitHub sem remoto do projeto).
  Versões conferidas no proxy do Go, no README da tag v2.8.2 do oapi-codegen e no README do kin-openapi.

## 5. Pendências e riscos
- POTENTIAL RISK: bloqueio de conta por terceiros via limite por e-mail (ADR 0007).
- **Bloqueio de produto:** Pacote MVP e OpenAPI oficial.
- River (migrator próprio + worker) e dispatcher do outbox → SSE: ainda não implementados.
- Fluxos que dependem de e-mail (convite, recuperação de senha, alertas): adiados com o provedor.
- Rate limit por processo; IP via `RemoteAddr` (ADR 0007).
- `role_assignments.scope_id` sem FK até existirem equipes/projetos.
- RLS não protege contra aplicação comprometida (ADR 0003).
- TDM-GCC 10.3 não linka o sqlc com cgo; usar `CGO_ENABLED=0 go tool sqlc` (o `-race` funciona).

## 6. Próximas etapas sugeridas
1. **Fase 3 — frontend**: Vite + Vue 3 + TS, Router, Pinia, TanStack Query (sem persistência), Tailwind + shadcn-vue,
   cliente tipado do contrato (`openapi-typescript`), tela de login, seleção de empresa, layout responsivo, Playwright.
2. River + outbox dispatcher + `GET /api/v1/events` (SSE) com autorização por evento.
3. Quando o Pacote MVP chegar: comparar com migrations/contrato e iniciar a Fase 4 (comercial).

## 7. Prompt de retomada
```
Retome o projeto da plataforma SaaS para integradoras solares em a pasta local do repositório.
Use o PROMPT MASTER anterior como instrução principal. Antes de tudo:
1) leia README.md, docs/CONTINUIDADE.md e docs/adr/0001..0007;
2) rode `git log --oneline` e `git status`, `.\scripts\dev-db.ps1 start` e `.\scripts\test-db.ps1`
   e confirme que tudo passa (REQUIRE_DB=1);
3) verifique se chegaram o Pacote de Especificação do MVP e o OpenAPI oficial (pasta do projeto e Downloads);
   se chegaram, compare com migrations 00001–00007 e com contracts/openapi/v1/openapi.yaml e registre
   divergências em ADR antes de modelar CRM/propostas/projetos.
Próxima entrega: Fase 3 (fundação do frontend) ou River/SSE, conforme a seção 6.
Não edite migrations já aplicadas; mudança de rota exige mudança no contrato. Não faça push sem autorização.
```

## 8. Fase 3 (frontend) — EM ANDAMENTO (interrompida por limite de uso em 2026-11-27)
Feito e verificado: `apps/web` com versões exatas (Vue 3.5.45, Vite 8.3.8, TS 5.9.3, Pinia 4.1.0, Vue Query 5.107.1,
Tailwind 4.3.5, Reka UI 2.11.0, openapi-fetch 0.17.0); tipos gerados do contrato; tokens com contraste AA medido
(30 testes PASS); cliente tipado, sessão (CSRF só em memória), guards, telas de entrada, escolha de empresa, layout,
início, membros (revogação com confirmação) e 404. `vue-tsc --build` e `vite build` PASS.
Backend: limites de login configuráveis (LOGIN_LIMIT_PER_IP/EMAIL) e `cmd/seed-e2e`.
Pendente: testes Vitest de cliente/guards/login, Playwright E2E (`e2e/run.mjs`, config, cenários do advisor),
instalação dos navegadores (autorizada pelo dono), CI do web, ADR 0008 (versões, TS 5.9, topologia), PWA
(pendente), ESLint (pendente), checklist dos 20 itens, rodar suíte Go completa após mudanças de config.
