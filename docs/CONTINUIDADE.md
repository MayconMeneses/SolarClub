# Relatório de continuidade — atualizado em 2026-11-27 (Fase 4 provisória)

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

## 6. Próximas etapas sugeridas (histórico da Fase 2 — a lista atual está na seção 10)
1. **Fase 3 — frontend**: Vite + Vue 3 + TS, Router, Pinia, TanStack Query (sem persistência), Tailwind + shadcn-vue,
   cliente tipado do contrato (`openapi-typescript`), tela de login, seleção de empresa, layout responsivo, Playwright.
2. River + outbox dispatcher + `GET /api/v1/events` (SSE) com autorização por evento.
3. Quando o Pacote MVP chegar: comparar com migrations/contrato e iniciar a Fase 4 (comercial).

## 7. Prompt de retomada
```
Retome o projeto da plataforma SaaS para integradoras solares na pasta local do repositório.
Use o PROMPT MASTER anterior como instrução principal. Antes de tudo:
1) leia README.md, docs/CONTINUIDADE.md e docs/adr/0001..0016;
2) rode `git log --oneline` e `git status`, `.\scripts\dev-db.ps1 start` e `.\scripts\test-db.ps1`
   e confirme que tudo passa (REQUIRE_DB=1);
3) para jobs: `go run ./cmd/migrate river-up` e `go run ./cmd/worker` (ADR 0009);
4) verifique se chegaram o Pacote de Especificação do MVP e o OpenAPI oficial (pasta do projeto e Downloads);
   se chegaram, compare com as hipóteses H4–H14 do ADR 0011, as migrations 00011–00013 e
   contracts/openapi/v1/openapi.yaml, e registre divergências em ADR antes de mudar o comercial.
Próxima entrega: ver seção 10 (Fase 4 está provisória; documentos, tarefas e exceções ainda fora). Para o frontend: `cd apps/web; npm ci; npm run lint; npm test; npm run e2e`.
Não edite migrations já aplicadas; mudança de rota exige mudança no contrato. Repositório remoto: origin
(github.com/MayconMeneses/SolarClub); o proprietário autorizou enviar as atualizações por ele.
```

## 8. Fase 3 (frontend) — concluída em 2026-11-27
**Entregue:** `apps/web` (Vue 3 + Vite + TS 5.9.3, Pinia, TanStack Query, Tailwind v4, Reka UI, openapi-fetch),
telas de entrada, escolha de empresa, layout, início, membros (revogação com confirmação) e 404; design system por
tokens com contraste AA testado; ADR 0008; checklist dos 20 itens em `docs/architecture/checklist-site.md`.
Backend: `LOGIN_LIMIT_PER_IP/EMAIL` configuráveis (padrões iguais) e `cmd/seed-e2e`. `scripts/dev-db.ps1 start`
não trava mais (pg_ctl sem espera + pg_isready).

| Gate | Resultado | Evidência |
|---|---|---|
| Suíte Go completa (após mudança de config) | **PASS** | `scripts/test-db.ps1` |
| Vitest (cliente, 401 global, guardas, safeRedirect, store, login, contraste) | **PASS** | 48 testes |
| `vue-tsc --build`, `vite build` | **PASS** | executados |
| E2E Chromium, Firefox, WebKit, celular 360 px | **PASS** | 32/32 na execução final (inclui larguras 320–1920 px e checagem de origem coletada no afterEach, validada por mutação) |
| Revisão visual (skill sem-cara-de-ia) | **PASS** | detector: 0 sinais em 30 arquivos; capturas 360/1366 px claro e escuro (`E2E_SCREENS=1`); textos que prometiam fluxos inexistentes corrigidos |
| Sem dado privado no navegador; único cookie `__Host-session`; só requisições à própria origem | **PASS** | E2E |
| E2E estável sob carga | **PASS com ressalva** | numa execução anterior 1/32 (WebKit) caiu com "browser has been closed"; WebKit isolado 8/8 duas vezes |
| Vitest estável | **PASS com ressalva** | 1 rodada com 2 falhas (1º teste de 2 arquivos) logo após o E2E; depois 5/5 rodadas 48/48, inclusive com cache limpo. Causa não reproduzida (hipótese: carga de processos do E2E). `testTimeout` elevado para 20 s |
| CI do web | **NOT_RUN** | sem remoto |
| E2E no CI | **NOT_RUN** | exige API + PostgreSQL + navegadores no runner |
| Lighthouse / Core Web Vitals; leitor de tela/axe | **NOT_RUN** | ferramenta indisponível |

**Achados reais do E2E:** (0) rolagem horizontal na tela de Início com 320 px (cabeçalho) → marca vira só ícone abaixo de 360 px; teste cobre 320, 360, 768, 1366 e 1920 px; (1) WebKit/Windows não guarda cookie `Secure` em http → E2E em HTTPS local (sem afrouxar o
cookie); (2) vue-router grava `vue-router:scroll` no sessionStorage (só números) → aceito e verificado; (3) com 8
workers o login passou de 5 s por disputa de CPU (API sozinha: 70 ms em série) → 3 workers.

**Desvio decidido:** componentes próprios no padrão shadcn-vue em vez do CLI (ADR 0008; escolha delegada pelo proprietário em 2026-11-27).
**Processo:** o commit `ad17950` entrou com 2 testes Vitest falhando (cadeia de comandos com `;`); corrigido em `0f36360`.

**Pendente:** PWA (só assets públicos), ESLint, política de privacidade e termos (texto jurídico), status 404 real
no servidor de produção, ícones de app, CSP da SPA em produção.

## 9. River, outbox e SSE — concluído em 2026-11-27
**Entregue:** migrations 00008/00009/00010, `cmd/migrate river-up`, `cmd/worker`, job `sessions.purge_expired`,
`GET /api/v1/events` (contrato 0.3.0), evento `tenant.member.revoked`, `useRealtime` no frontend, ADR 0009.

| Gate | Resultado | Evidência |
|---|---|---|
| Suíte Go completa (`-race`, `REQUIRE_DB=1`) | **PASS** | inclui `internal/platform/jobs` e testes SSE |
| Tabelas do River fora do `public`; worker inicia como `solar_app`; limpeza remove só o que passou da retenção | **PASS** | `jobs_test.go` |
| Job inserido em transação desfeita não fica na fila | **PASS** | `TestInsertTxFollowsBusinessTransaction` |
| SSE: só a própria empresa; vendedor não recebe aviso de membros | **PASS** | `TestStreamDeliversOnlyOwnTenantAndPermittedEvents`; mutação (sem filtro) falhou como esperado |
| SSE encerra com logout, revogação do membro e troca de empresa | **PASS** | `TestStreamEndsWithSession`; mutação (sem revalidar sessão) falhou em logout e troca |
| `Last-Event-ID` retoma; sem ele não reenvia histórico | **PASS** | `TestStreamResumesFromLastEventID` |
| NOTIFY sem conteúdo | **PASS** | `TestOutboxNotifyCarriesNoPayload` |
| Shutdown fecha streams abertos rapidamente | **PASS** | `TestShutdownClosesOpenStreams` |
| Vitest (53, inclui tempo real e regressão do diálogo) | **PASS** | regressão do diálogo falha no código antigo (verificado) |
| E2E completo, incluindo tempo real (Chromium) | **PASS** | 33 passaram; tempo real só no Chromium (altera o cenário) |
| `river-up` e worker no `solar_dev` | **PASS** | 8 versões do River aplicadas; worker executou a limpeza na partida |
| Stream não renova a inatividade (abertura/reconexão) | **PASS** | `TestStreamDoesNotRenewIdleTimeout`; falha com o middleware que renova (verificado) |
| `auth_purge_sessions` recusa corte amplo (00010) | **PASS** | `TestPurgeSessionsRejectsWideCutoff`; falha sem a 00010 (verificado) |
| Tempo real em Firefox, WebKit e celular | **NOT_RUN** | cenário só no Chromium (altera o cenário compartilhado) |
| Checagem de origem nas abas extras do teste de tempo real | **NOT_RUN** | o coletor só cobre a página principal do teste |
| Parada do worker por sinal no Windows | **NOT_RUN** | `taskkill` não entrega SIGTERM |
| Escala do SSE (N streams × consultas por aviso) | **NOT_RUN** | não medido |

**Defeitos reais encontrados pelo E2E e corrigidos:** (1) o `AlertDialogAction` do Reka fechava o diálogo antes do
"confirmar", zerando o alvo — a revogação pela tela não acontecia (não havia E2E de revogação antes); (2) a lista
de empresas vinha do cache depois da revogação, mostrando a empresa perdida.

## 11. Pendências antes da Fase 4 — concluído em 2026-11-27
**Entregue:** PWA online-first (service worker próprio, manifesto, ícones, página offline), ESLint com tipos e passo
no CI, CSP e cabeçalhos no build servido, axe nas telas, medição de desempenho, tempo real nos quatro navegadores,
evento `session.changed` (contrato 0.3.1), inventário de dados para a política de privacidade. ADR 0010.

| Gate | Resultado | Evidência |
|---|---|---|
| ESLint (`--max-warnings 0`, regras de tipos) | **PASS** | `npm run lint`; arquivo com promessa solta reprovado (verificado) |
| Typecheck, Vitest (54), build | **PASS** | `vue-tsc --build`, `vitest run`, `vite build` |
| Suíte Go completa (`-race`, `REQUIRE_DB=1`) | **PASS** | `scripts/test-db.ps1`; sem o envio de `session.changed` os 3 subtestes de fim de stream falham (mutação) |
| E2E completo, 3 rodadas seguidas | **PASS** | 3 rodadas completas: 38 (Chromium, Firefox, celular) + 11 (WebKit, passada separada) passaram em cada uma; 20 ignorados por desenho (capturas sob demanda; axe fora do motor Chromium) |
| Tempo real em Chromium, Firefox, WebKit e celular | **PASS** | uma Rita por projeto (`cmd/seed-e2e`) |
| Origem e CSP checadas por contexto (abas extras e worker) | **PASS** | coletor no `BrowserContext` + evento `securitypolicyviolation` |
| Worker: API nunca servida pelo worker; Cache Storage só com arquivos públicos do build | **PASS** | duas mutações no `sw.js` (responder `/api/v1/members`; só gravar no cache) reprovadas pelo E2E |
| Página offline sem rede | **PASS** em Chromium, WebKit e celular | Firefox: **NOT_RUN** — o modo offline do Playwright serve pelo cache HTTP sem passar pelo worker; lá só se confere que nenhum dado da empresa aparece |
| axe (WCAG A/AA), claro e escuro | **PASS** Chromium e celular; WebKit 1× com `E2E_AXE_ALL=1` | Firefox **NOT_RUN** (o axe derruba a página: "Page crashed"; sem axe o teste passa) |
| Desempenho da entrada (LCP, CLS, peso) | **PASS** | `perf.spec.ts`, Chromium local sem limitação: LCP 1244 ms, CLS 0,003, 128 KB transferidos (orçamento: < 2500 ms, < 0,1, < 400 KB) |
| Lighthouse / dados de campo | **NOT_RUN** | não instalado; medição acima é local |
| CSP/cabeçalhos/`Cache-Control` do `sw.js` em produção | **NOT_RUN** | hospedagem adiada |
| Política de privacidade e termos | **BLOCKED** | texto jurídico do proprietário; insumo em `docs/legal/inventario-de-dados.md` |
| CI, parada do worker por sinal no Windows, escala do SSE | **NOT_RUN** | sem remoto; `taskkill` sem SIGTERM; não medido |

**Defeitos reais encontrados e corrigidos:** (1) WebKit: a aba da pessoa revogada continuava na empresa (o fim do
stream não chegava à página) → `session.changed`; (2) axe: botão do menu com nome acessível diferente do texto
visível (WCAG 2.5.3); (3) axe: menu modal deixava a tela com `aria-hidden` e elementos focáveis.
**Ambiente de teste:** Chromium só registra service worker com certificado autoassinado usando
`--ignore-certificate-errors` (só no navegador de teste); WebKit para Windows fecha sob carga junto com os outros
navegadores → `npm run e2e` roda o WebKit em passada separada; espera por asserção 10 s (login medido na API sob
carga: p90 1,7 s, máx. 2,7 s).
**Ícones (logo provisório do proprietário, 2026-11-27):** a imagem enviada veio com o quadriculado de
"transparência" pintado nos pixels; `apps/web/scripts/limpar-logo.py` (Python + Pillow/NumPy, ferramenta local, fora
do build) remove o fundo e grava `apps/web/design/logo-provisorio.png`; `node scripts/gen-icons.mjs` gera favicon 32,
192, 512, maskable 512 e apple-touch 180. Restam pequenos recortes na borda direita da moldura do painel (invisíveis
nos tamanhos de ícone). Quando vier o logo final (de preferência PNG com transparência real ou SVG), trocar o
arquivo em `design/`, rodar o gerador e o E2E do PWA.
**Dependências novas (dev):** eslint 10.14.0, @eslint/js 10.0.1, eslint-plugin-vue 10.12.1, typescript-eslint 8.72.2,
vue-eslint-parser 10.4.2, globals 17.14.0, @axe-core/playwright 4.14.0, axe-core 4.14.0. `npm audit`: 12 moderados só
em ferramentas de desenvolvimento (ADR 0010).

## 12. Fase 4 provisória (comercial para projeto) — 2026-11-27
Decisão do proprietário: seguir sem o Pacote MVP, tudo marcado como provisório (ADR 0011, hipóteses H4–H14).
**Entregue:** migrations 00011–00013; módulo `apps/api/internal/modules/commercial` (clientes, contatos,
oportunidades, atividades, propostas, versões, envio, aceite, projetos); contrato 0.4.0; telas Clientes,
Oportunidades, Proposta e Projetos; permissões novas (matriz em `docs/architecture/rbac-matrix.md`).

| Gate | Estado | Evidência |
|---|---|---|
| Gate do Release 1 ("venda aprovada vira projeto mantendo versão, itens, documentos e valores") | **Parcial** | Versão, itens e valores: PASS (Go `TestAcceptanceCreatesProjectOnce` compara item a item; E2E `commercial.spec.ts` nos 4 navegadores). Documentos: NOT_RUN (fora da fase). |
| Vendedor só vê o que é dele (H6) | PASS | `TestCRMSellerOwnershipAndScope`, `TestProposalVersionsAreImmutableAfterSend`, `TestAcceptanceCreatesProjectOnce` (colega → 404). Mutação (filtro desligado) detectada. |
| Isolamento entre empresas e imutabilidade no banco (app_runtime) | PASS | `TestCommercialOpportunityIsolation`, `TestProposalVersionImmutableInDatabase`, `TestEveryTableHasRowLevelSecurity`. |
| Aceite simultâneo cria um projeto só | PASS | Duas requisições em paralelo → um 201 e um 200 com o mesmo projeto; mutação (idempotência desligada) detectada. |
| Arredondamento (H9) | PASS | `TestLineTotalRoundsHalfUp` (Go), `format.test.ts` (Vitest), CHECK no banco. |
| Acessibilidade das telas novas | PASS (Chromium desktop e celular, Firefox) / WebKit só com `E2E_AXE_ALL=1` | axe claro e escuro no E2E comercial e no a11y.spec. Firefox: o navegador de teste caía com axe + menu aberto + navegação no app (isolado em experimento); o teste recarrega a página nesse ponto. |
| Sem rolagem horizontal (320–1920 px) | PASS | E2E comercial (Chromium varre 320/768/1366/1920; celular 360). |
| CI | NOT_RUN | Repositório remoto ainda não existe. |

**Defeitos achados e corrigidos:** tabela do rascunho alargava a página no celular (`sr-only` absoluto escapando da
área rolável); tabelas só de leitura sem acesso por teclado; erro de envio sumia (editor remontava ao mudar a
revisão); menu principal estourava em tela estreita.
**Instabilidade do Firefox — explicada e corrigida:** reproduzida com 8 execuções em 4 processos (4 falhas) e
analisada pelo trace: sob CPU saturada, a lista só mostrava a atividade depois de uma nova busca que passava de
10 s. A tela agora insere na hora o item confirmado pela API (atividades e contatos); depois, 6 de 6 no Firefox.
As demais falhas da reprodução eram login lento (Argon2id) com 4 Firefox em paralelo, acima do normal de 3 processos;
o teste comercial tem prazo de 180 s no Firefox e no WebKit.
**Limitações conhecidas:** título da página é por tipo de
tela; nenhum evento comercial vai para o SSE; atividades e observações são texto livre imutável (ver inventário
de dados).
**E2E:** 3 rodadas completas antes da correção do editor e 2 depois, cada uma com 53 passaram e 0 falharam nos 4 navegadores (o WebKit em passada separada); o teste comercial isolado no Firefox teve 1 falha em 7 execuções (acima).

## 13. Tarefas e painel de pendências — 2026-11-27 (ADR 0012, provisório)
- Migration 00014, contrato 0.5.0, telas de tarefas (oportunidade) e "Pendências comerciais" (Início).
- Testes: `TestTasksAndExceptionsPanel` (pendências por tipo, alcance do vendedor, colega 404, engenharia 403,
  conclusão auditada e definitiva), `TestOpportunityTaskImmutableWhenDone` (banco, como app_runtime), E2E
  "tarefa atrasada aparece nas pendências do Início e sai ao ser concluída" (4 navegadores, axe, larguras).
- Achado corrigido: painel alargava o Início de 320 a 360 px.
- axe no Firefox: o navegador de teste também caía ao repetir a análise depois de navegar no app; a análise no
  Firefox agora roda numa aba nova no mesmo endereço (estado não salvo da tela fica de fora nessa análise; o
  Chromium cobre o rascunho preenchido).
- E2E completo: 4 rodadas com estas mudanças; 2 tiveram 1 falha cada, ambas investigadas pelo trace e corrigidas:
  axe no Firefox (agora em aba nova; espera o título, não 'networkidle', porque o SSE fica aberto) e PWA offline
  (o modo offline do Playwright nem sempre vale para o worker no Chromium; o teste também derruba a navegação por
  rota, só no Chromium; e o worker busca a navegação com `cache: 'no-store'`). Depois: PWA 24/24 nos 4 navegadores,
  Firefox 15/15 (a11y + comercial) e rodada completa final 63/63.
- README com capturas de tela (`docs/images`, dados sintéticos) geradas por `e2e/readme-shots.spec.ts`.
- Repositório: https://github.com/MayconMeneses/SolarClub (**público** desde a decisão do dono; todos os direitos
  reservados, ver `LICENSE`), branch `main`. Commits com o e-mail privado do GitHub. Por ser público, nada de segredo,
  dado pessoal ou detalhe da máquina do dono entra aqui; varredura de segredos antes de cada envio.

## 14. Documentos — 2026-11-27 (ADR 0013, provisório)
| Gate | Estado | Evidência |
|---|---|---|
| Gate do Release 1 (versão, itens, **documentos** e valores) | PASS no ambiente local | `TestProjectShowsOpportunityDocuments` (Go) e E2E "documento: envio, verificação no worker, download e o mesmo documento no projeto" (4 navegadores). |
| Fluxo §9.3 (link de uso único, checksum, quarentena, verificação, download) | PASS | `TestDocumentUploadVerifyDownload`: SVG e tamanho acima do limite recusados, tipo divergente 415, maior que o declarado 413, link adulterado 403, reenvio 409, checksum errado recusado, EICAR e PDF falso recusados, download anexo `no-store`, links fora do log, colega 404, engenharia 403. Mutação (download sem verificação) detectada. |
| Banco | PASS | `TestDocumentsIsolationAndStateGuard` (RLS, chave presa à empresa, estados só avançam, sem DELETE). |
| Fail closed em produção | PASS | `TestLoadRuntimeFailsClosedInProduction`. |
| Driver S3 e antivírus reais | BLOCKED | Escolha do provedor (hospedagem). |
| Limpeza física de arquivos enviados e nunca concluídos | PASS | Migration 00017 e job periódico; `TestCleanupAbandonedDocuments` (duas empresas, só os abandonados mudam, arquivo apagado, histórico, repetir é seguro; mutação sem apagar detectada) e `TestCleanupRefusesShortCutoffs`. |

E2E: duas rodadas acharam a oportunidade mais larga que o celular com o painel de documentos (corrigido: grid com
mínimo zero e campo de arquivo limitado); rodada completa final 67/67. **Intermitente sem causa conhecida:** uma vez
(em cerca de 10 rodadas) no WebKit, a outra aba da proprietária não mostrou "Revogado" em 10 s; o trace mostra o canal
SSE aberto e nenhuma nova busca da lista, mas não grava o conteúdo do canal. Se repetir, registrar o tráfego do SSE
(API com E2E_API_LOG=1) antes de mexer no teste.
**Timeline (2026-11-28, ADR 0014):** feita. `TestTimelineRecordsEveryStep` confere os 15 eventos na ordem do caminho
completo; `TestOpportunityEventsAppendOnly` (banco); E2E confere documento, aceite, projeto e mudança para Ganha no
histórico.
E2E em 2026-11-28: Chromium, celular e WebKit passaram nas 2 rodadas completas. Firefox **não verificado hoje**: falhas
em pontos diferentes a cada rodada (login parado em "Entrando…" por mais de 10 s, página presa em "Carregando…", erro
interno do navegador de teste ao fechar abas), com a máquina em 1,1 GB livres de 7,9 GB (WSL ~1 GB e 28 servidores
MCP abertos). Sozinho, o Firefox passou 16/17 (falha: login lento). Reverificado com um processo por vez
(`npm run e2e -- --project=firefox --workers=1`, 0,7 GB livres): **17/17 passaram** — as falhas eram falta de memória.

## 15. Release 2 provisório — 2026-11-28 (ADR 0016)
Fatia 1 (vínculo ao projeto e acesso por projeto): feita. Próximas fatias, nesta ordem: pendências e protocolo com
a distribuidora; custos; unidade consumidora e vistoria; checklists versionados. As fatias 2 e 3 cumprem a regra
de pronto do Release 2.

Fatia 2 (pendências e protocolo, ADR 0017, migration 00019): feita em 2026-11-29. Pendência acompanhável com
responsável, fonte, estado e próxima ação obrigatórios (CHECK no banco e 422 na API), protocolo ao aguardar a
distribuidora, fechamento definitivo e aprovação da distribuidora como fato separado com evidência. Atrasadas em
Projetos, no alcance de cada pessoa. Ficou para depois: evidência por documento verificado (fatia 4), correção de
fato registrado (sem caminho pela aplicação), tempo real das pendências. Próxima: custos (fatia 3).

Fatia 3 (custos, ADR 0018, migration 00020): feita em 2026-11-29. Origem gravada e imutável, estado que só avança,
pago e cancelado definitivos, totais por estado ao lado do vendido; só escopo de empresa (proprietário,
administrador, financeiro). Ficou para depois: margem calculada, custo vindo direto dos itens vendidos, anexar o
documento de origem (depende da fatia 4). Próxima: unidade consumidora e vistoria (fatia 4).

Fatia 4a (local/UC, vistoria e documentos técnicos para a engenharia, ADR 0019, migration 00021): feita em
2026-11-29. Próxima: 4b (a engenharia envia fotos da vistoria; decidir se "realizada" passa a exigir foto), depois
checklists versionados (fatia 5). Ficou para depois: sites na tela do cliente, mais de um site por projeto.

Fatia 4b (fotos da vistoria pela engenharia, ADR 0020, migration 00022): feita em 2026-12-01. Ligar foto a uma
vistoria e exigir evidência ficam para a fatia 5 (checklists versionados), que é a próxima.

Fatia 5a (modelos de checklist versionados, ADR 0021, migration 00023): feita em 2026-12-01. Proprietário e
administrador escrevem modelos; versão publicada é imutável no banco e exige a origem dos requisitos; a tela avisa
que o conteúdo é da empresa. Próxima: 5b (aplicar ao projeto, respostas auditáveis, foto verificada como evidência,
vistoria realizada exige o checklist ligado concluído). A exceção autorizada da invariante 6 fica NOT_RUN até existir
instalação.

Fatia 5b (checklist no projeto, ADR 0022, migration 00024): feita em 2026-12-01. Versão fixada ao aplicar, respostas
com autor e data (auditadas), foto só verificada do projeto, concluído definitivo, vistoria realizada exige o
checklist ligado concluído. A fatia 5 encerra o plano do Release 2 provisório (ADR 0016). Cobertura complementar (migration 00025): reconferência da foto na conclusão, papéis e axe no WebKit.
Próximo, pedido pelo dono: Release 3 provisório, fatia 6a (instalação, equipe, agenda e exceção autorizada).

Fatia 6a (instalação, equipe e agenda, ADR 0023, migration 00026): feita em 2026-12-01. Estados da §11.3 até a conclusão,
equipe só de vinculados, agenda no alcance, conclusão com checklist ou exceção autorizada (invariante 6 coberta).
Próximas fatias do Release 3 dependem do dono: prestador externo com convite (e-mail adiado), seriais e
comissionamento/dossiê (armazenamento S3 BLOCKED).

Fatia 6b (equipamentos com número de série, ADR 0024, migration 00027): feita em 2026-12-01. Serial imutável, troca
guardando o anterior (invariante 4), anulação com motivo, histórico só de inclusão. Restam no Release 3: prestador
externo (e-mail) e comissionamento/dossiê (armazenamento S3), dependentes do dono.

Release 4 provisório, fatia 7a (chamados de pós-venda, ADR 0026, migration 00028): feita em 2026-12-03. Chamado ligado
ao projeto e, opcionalmente, a um equipamento instalado; estados da §11.4 com dois desvios registrados (resolver direto
de qualquer estado ativo; reabrir um resolvido); trilha só de inclusão; lista geral no alcance.

Release 4 provisório, fatia 7b (ordens de serviço do chamado, ADR 0027, migration 00029): feita em 2026-12-03. Visita
com técnico, data e período; agendada → em execução → concluída ou cancelada, com resultado; o chamado não resolve com
ordem aberta; eventos na trilha do chamado.

Release 4, exportação de dados essenciais e da auditoria (ADR 0028, migration 00030): feita em 2026-12-04. Download
síncrono em ZIP de CSVs, sem arquivo guardado; só proprietário e administrador.

Release 4, exercício de restore (ADR 0029, sem migration): feito em 2026-12-04, local PASS.
- Scripts `backup.ps1`, `restore.ps1` e `restore-check.ps1` (gpg AES-256; restore só em banco novo; verificação de
  conteúdo, RLS, políticas, gatilhos, GRANTs e SHA-256 dos anexos). Passo a passo em `docs/runbooks/backup-e-restore.md`.
- As frases-senha ficam só na máquina do dono, fora do repositório; ele precisa guardar cópia fora da máquina.
- Produção: BLOCKED (falta ambiente, backup gerenciado do banco e cópia do R2).
- Achado: o E2E usa o banco `solar_dev` com armazenamento temporário, e 136 documentos ficaram sem arquivo.

Release 4, revisão de segurança e regressão (ADR 0030, sem migration): feita em 2026-12-06.
- Relatório em `docs/security/revisao-release4.md`.
- Teste novo para todas as rotas: sessão, CSRF e mesma origem.
- Achado F1 corrigido: extensão dupla no download.
- Job `seguranca` no CI. A primeira execução no GitHub ainda não foi observada; `govulncheck` não rodou localmente.
- Regressão completa PASS (Go, Vitest e E2E nos 4 navegadores).
- O Release 4 fica completo no que depende só do código.
- Gate de dados reais: BLOCKED. Falta, do dono: pentest independente, antivírus, R2, backup gerenciado, HSTS com
  domínio e revisão jurídica.

## 10. Próximas etapas sugeridas
1. Quando o Pacote MVP chegar: comparar com o ADR 0011 (H4–H14) e migrar o comercial provisório.
2. Escolher o provedor de armazenamento (S3 compatível) e de antivírus para ligar documentos em produção
   (ADR 0013, BLOCKED).
3. Despacho externo do outbox (`published_at`) quando houver integração (e-mail/WhatsApp adiados).

## 16. Pendências do dono — revisão em 2026-12-01
- Política de privacidade e termos: rascunhos em `docs/legal/*-rascunho.md`. Aguardam dados da empresa, decisões
  (papel controlador/operador, bases legais, prazos, suboperadores) e revisão de advogado antes de virar página pública.
- Links quebrados (item 19): `e2e/links.spec.ts` (varredura automática; mutação detectada). axe no WebKit com
  `E2E_AXE_ALL=1` nas telas novas: sem violações.
- Repositório: público, por decisão do dono.
- Decisões do dono em 2026-12-02: Cloudflare R2 (feito, ADR 0025; falta a conta e as chaves, e o antivírus); e-mail
  depois; tornar o repositório público (varredura de segredos no histórico limpa; feito pelo dono no GitHub);
  compactar os VHDs (o WSL recusou o modo esparso por risco de corrupção; script com diskpart
  guardado na máquina do dono, fora do repositório, a rodar como administrador por ele).
- CI (ADR 0030): abrir o GitHub Actions no último commit e conferir os jobs `api`, `web` e `seguranca`. É a primeira
  execução do `seguranca`. Se vier vermelho, mandar o log.
- Backup (ADR 0029): copiar as duas frases-senha do backup para fora desta máquina,
  guardadas separadas uma da outra e dos backups. Sem eles, nenhum backup abre.
- Continuam com o dono: antivírus, provedor de e-mail, Pacote MVP, dados da empresa e revisão jurídica da política e dos termos.

## 17. Portal do cliente — 2026-12-07 (ADR 0031, migration 00031)
- Feito: convite por link, resgate, portal com projetos e documentos publicados, publicação pela equipe e barreira
  por sessão nos dois sentidos. Evidência no CHANGELOG e no adendo (seção 6) do relatório de segurança.
- Ainda abertos:
  - recuperação de senha da conta de portal: depende do provedor de e-mail;
  - incluir o portal no escopo do pentest independente.
  - revisão interna do portal feita em 2026-12-14 (seção 9 do relatório de segurança; ADR 0038).
- Exportação: decidido e feito em 2026-12-07. Contas, convites e publicações do portal entram no ZIP de dados
  essenciais, sem o hash do token.

### Chamados pelo portal — 2026-12-10 (ADR 0032, migration 00032)
- Feito: o cliente abre chamado e conversa com a equipe; a equipe responde pelo projeto. Evidência no CHANGELOG.
- Escolha do equipamento pelo cliente: feita (ADR 0035). Fica para depois: aviso por e-mail (depende do provedor).
- Aviso de resposta nova dentro do portal: feito (ADR 0039, migration 00034).
- Avaliação do atendimento pelo cliente: feita (ADR 0040, migration 00035); painel de médias feito (ADR 0041).
- Visita técnica no chamado do portal: feita (ADR 0042).
- Novidades do chamado no portal (foto, visita marcada, remarcada ou cancelada, resolvido): feito (ADR 0044, migration
  00037, contrato 0.29.0).
- Visitas de pós-venda na agenda de campo e no Início, com equipe, filtro por pessoa e aviso de mesmo horário: feito (ADR
  0045, contrato 0.30.0, sem migration). Fica para depois: vistoria na agenda e aviso ao preencher o agendamento.

### Dez melhorias de uso — 2026-12-23 (ADR 0046 a 0049, migrations 00038 e 00039, contrato 0.31.0)
- Foto do local pela equipe de campo, atalhos e formulários recolhidos no projeto, busca nas listas, etapa e atraso nas
  listas, contatos tocáveis, "Responder" no portal e proposta para imprimir. Evidência no CHANGELOG.

### Foto no chamado — 2026-12-10 (ADR 0033, migration 00033)
- Feito: o cliente anexa fotos ao chamado; a equipe baixa pela conversa. Evidência no CHANGELOG.
- Metadados (EXIF) da foto do chamado: resolvido no ADR 0034.
- A equipe também envia foto no chamado do portal (ADR 0043, migration 00036, contrato 0.28.0): 5 vagas de cada
  lado; cada lado só conclui a própria foto.
- Ver a foto na tela, sem baixar: feito.
- Metadados das fotos da vistoria: também removidos (ADR 0034). Os das fotos dos outros documentos: removidos (ADR 0036). PDF fica como chega, para não anular assinaturas (ADR 0037, decisão do dono).
