# Revisão de segurança — Release 4 (2026-12-06)

Revisão interna, feita pelo próprio time de desenvolvimento. **Não substitui** o pentest independente nem o reteste
exigidos pela §12.1 antes de dados reais. Decisões no ADR 0030.

Estados usados: PASS (evidência executada), FAIL, BLOCKED (depende de algo de fora), NOT_RUN (não executado) e
N/A (a função não existe ainda).

## 1. Varreduras automáticas
| Verificação | Ferramenta | Resultado |
|---|---|---|
| SAST | Semgrep 1.184.0 (`p/golang`, `p/gosec`, `p/typescript`, `p/javascript`) em 252 arquivos | **PASS**: 0 achados |
| Segredos no código | Semgrep `p/secrets` | **PASS**: 0 achados |
| Segredos no histórico | busca em todos os 48 commits, por padrões e pelos valores reais locais | **PASS**: 0 achados |
| SCA web, produção | `npm audit --omit=dev` | **PASS**: 0 vulnerabilidades |
| SCA web, desenvolvimento | `npm audit` | ver abaixo |
| SCA Go | `govulncheck` | **NOT_RUN** localmente; entrou no CI |
| SBOM | `npm sbom` (CycloneDX, 67 componentes de produção) e `cyclonedx-gomod` no CI | web PASS local; Go só no CI |

**Prova de que o Semgrep funciona.** Um arquivo-isca com SQL concatenado, MD5 e HTTP sem TLS gerou 4 achados. O zero
do projeto é real.

**Dependências de desenvolvimento.** Havia 13 vulnerabilidades:
- 1 crítica: `cross-spawn`, injeção de comando no Windows, via ESLint;
- 12 moderadas: ReDoS no `minimatch` e no `glob`.

O que foi feito:
- `npm audit fix` sem mudança de versão maior;
- ESLint 10.14.0 → 10.16.0;
- typescript-eslint 8.72.2 → 8.74.0.

Restam **5 moderadas**, todas via `@vue/test-utils` → `js-beautify` → `glob`/`minimatch`:
- só rodam nos testes, com padrões escritos por nós;
- a única "correção" oferecida é voltar a uma versão maior anterior;
- risco aceito, revisar quando sair versão nova.

**Por que o `govulncheck` não rodou aqui.** A política de permissões desta sessão barrou baixar e executar a ferramenta.
Ele foi colocado no CI com versão fixada (v1.10.0), mas **ainda não houve execução observada no CI**.

## 2. Modelo de ameaças por fronteira (§12.1)
| Fronteira | Ameaças principais | Controles e evidência |
|---|---|---|
| Navegador | XSS; CSRF; clickjacking; dado pessoal guardado no aparelho | CSP estrita na API e no front (`default-src 'none'` na API); cookie `__Host-` com `HttpOnly`, `Secure` e `SameSite=Lax`; mesma origem e token CSRF em toda escrita (`TestEveryRouteEnforcesSessionCSRFAndOrigin`, novo); nada guardado no navegador (ADR 0028) |
| API | acesso sem sessão; quebra de autorização; enumeração; força bruta | sessão obrigatória em toda rota não pública (teste novo); RBAC no servidor; login sem revelar contas (`TestLoginDoesNotRevealAccounts`); limite de tentativas (`TestLoginRateLimited`); Argon2id com mínimo de 15 caracteres (`TestPasswordPolicy`) |
| Banco | vazamento entre empresas; papel privilegiado | RLS e política em toda tabela de empresa, forçada salvo as exceções nomeadas no teste (`TestEveryTableHasRowLevelSecurity`; ver seção 6); papel da aplicação sem privilégio (`TestRuntimeRoleIsNotPrivileged`); conexão do pool não carrega empresa (`TestPooledConnectionDoesNotLeakTenant`) |
| Armazenamento | link reutilizado ou adulterado; arquivo malicioso; nome enganoso | links assinados de uso único e com prazo (`TestSignerRejectsTamperExpiryAndPurpose`); conteúdo conferido pelos bytes iniciais; quarentena; tipo da lista permitida; nome do download com a extensão do tipo verificado (F1). Antivírus real: **BLOCKED** |
| Jobs | job de outra empresa; repetição | job gravado na mesma transação do negócio (`TestInsertTxFollowsBusinessTransaction`); verificação idempotente; worker com o papel da aplicação |
| Tempo real (SSE) | evento de outra empresa ou sem permissão | `TestStreamDeliversOnlyOwnTenantAndPermittedEvents`; o stream termina junto com a sessão |
| Logs | segredo, token ou link nos logs | `TestLogsDoNotContainSecrets`; links de download fora do log |
| Pipeline | dependência vulnerável; segredo no repositório | job `seguranca` no CI (novo); lockfile exato; varredura do histórico limpa |
| Backups | cópia legível; restore falho | gpg AES-256 com frases-senha separadas; exercício de restore PASS (ADR 0029) |
| Suporte e integrações | — | **N/A**: não existem ainda (e-mail e WhatsApp adiados) |

## 3. Casos bloqueadores da §13.4
| Caso | Estado | Evidência |
|---|---|---|
| Empresa A acessa recurso da B por ID, URL, API, exportação, SSE ou documento | PASS | `TestCrossTenantIsolation`, `TestCommercialOpportunityIsolation`, `TestDocumentsIsolationAndStateGuard`, `TestTenantExports`, `TestStreamDeliversOnlyOwnTenantAndPermittedEvents`, testes HTTP por módulo |
| …por job | PASS (2026-12-10) | job na transação do negócio e com o papel da aplicação; empresa forjada no argumento da verificação de documento não altera nada nem audita (`TestVerifyJobWithForgedTenantTouchesNothing`) |
| Prestador acessa projeto não compartilhado; convite expirado | N/A (prestador); PASS (convite do portal, 2026-12-07) | prestador externo não existe. Convite do portal vencido, usado ou revogado recebe 410: `TestPortalInviteIsSingleUseHashedAndGuarded`, mutações detectadas (ver adendo) |
| Vendedor lê margem e custos | PASS | `TestProjectCostsKeepOriginAndState`; matriz RBAC (`TestEffectivePermissionsFollowSeedMatrix`) |
| Cliente acessa documento não publicado | PASS (adendo de 2026-12-07) | `TestPortalCustomerSeesOnlyOwnPublishedData` e E2E `portal.spec.ts`: não publicado, retirado ou de outro cliente não aparece nem baixa; o download revalida a publicação |
| Sessão revogada, expirada, fixada ou reutilizada após mudança de papel | PASS | `TestRevokeMemberEndsTheirTenantAccess`, `TestSessionsAreScopedAndExpire`, `TestLoginRejectsSessionFixation`, `TestSelectTenantRotatesSession`, `TestRoleChangeTakesEffectOnExistingSession` |
| CSRF | PASS | `TestCrossOriginAndCSRFRejected` e, para todas as rotas, `TestEveryRouteEnforcesSessionCSRFAndOrigin` |
| XSS | PASS | CSP; só PDF, JPEG e PNG (nada de SVG ou HTML) e `nosniff` |
| Rate limit, força bruta e enumeração | PASS | `TestLoginRateLimited`, `TestLimiterWindowAndConcurrency`, `TestLoginDoesNotRevealAccounts` |
| Recuperação de senha | N/A | a função não existe; depende do provedor de e-mail |
| Upload com MIME falso, checksum divergente, objeto sem confirmação ou URL expirada | PASS | `TestDocumentUploadVerifyDownload`, `TestMagicBytesAndDevScanner`, `TestCleanupAbandonedDocuments`, `TestSignerRejectsTamperExpiryAndPurpose` |
| Upload com extensão dupla | PASS, corrigido nesta revisão (F1) | `TestDownloadNameEndsWithVerifiedType` |
| Upload com conteúdo malicioso | BLOCKED | antivírus não escolhido; o scanner de desenvolvimento recusa só o EICAR e é proibido em produção (`TestLoadRuntimeFailsClosedInProduction`) |
| Job duplicado, retry e falha após commit | PASS parcial | verificação idempotente; job na mesma transação. Timeout e cancelamento ficam com o River, sem teste próprio |
| Perda de rede e retomada de envio | N/A | o envio retomável não foi implementado (envio único, online) |
| Concorrência em proposta, status e conversão | PASS | versão otimista (`TestOptimisticVersionRejectsStaleUpdate`) e testes de conflito por módulo |
| Backup e restore com chaves e anexos | PASS local; BLOCKED em produção | ADR 0029 |
| SQL injection e SSRF | PASS / N/A | só consultas parametrizadas (SQLC); SAST sem achado. Sem requisição de saída com URL vinda do usuário: o endpoint do R2 é configuração |

## 4. Achados desta revisão
| # | Severidade | Achado | Situação |
|---|---|---|---|
| F1 | Baixa | O nome do download mantinha qualquer extensão digitada (`fatura.pdf.exe`, `x.html`), embora tipo e bytes sejam conferidos | **Corrigido**: a extensão do tipo verificado vai no fim do nome; teste e mutação detectada |
| F2 | Média (processo) | O CI não tinha SAST, SCA, varredura de segredos nem SBOM (§13.2, item 8) | **Corrigido no CI**; a primeira execução no GitHub ainda não foi observada |
| F3 | Crítica em ferramenta de desenvolvimento | `cross-spawn` vulnerável via ESLint (só desenvolvimento, Windows) | **Corrigido** (7.1.2) |
| F4 | Baixa (teste) | Teste de login do Vitest intermitente em máquina lenta: o prazo de 1 s era curto para carregar a página inicial | **Corrigido**: o prazo foi para 10 s e a asserção não mudou; 6 de 6 rodadas PASS |
| F5 | Informativo | Os dados do E2E caem no banco da demonstração (ADR 0029) | **Corrigido**: o E2E usa o banco próprio `solar_e2e`, recriado a cada execução; contagem de todas as tabelas de `solar_dev` igual antes e depois de duas passadas |
| F6 | Baixa | `GET /exports/data` e `/exports/audit` têm efeito: gravam auditoria e geram um ZIP com dados pessoais. O cookie `SameSite=Lax` vai junto numa navegação vinda de outro site, então uma página de fora podia disparar o download e a auditoria no navegador de quem está logado (o atacante não lê o arquivo) | **Corrigido**: `Sec-Fetch-Site` `cross-site` ou `same-site` recebe 403 sem auditoria (`TestExportsRefuseCrossSiteNavigation`, mutação detectada); E2E da exportação PASS nos 4 navegadores |

## 5. Pendências antes de dados reais (gate do Release 4)
- Pentest independente e reteste (§12.1): **BLOCKED**, contratação pelo dono.
- Antivírus, R2, backup gerenciado e HSTS com domínio definitivo: **BLOCKED**, dependem do dono.
- Revisão jurídica da política de privacidade e dos termos: **BLOCKED**, depende do dono.
- `govulncheck` e o job `seguranca`: observados no CI em 2026-12-22. O `govulncheck` reprovava vários envios. Causa: 4
  vulnerabilidades publicadas (GO-2026-7038, 7049, 7051 e 7052) alcançadas pelo código, no Go 1.27.4 e no
  `golang.org/x/net` 0.62.0. **Corrigido** com Go 1.27.5 e `x/net` 0.64.0.
  - O YAML do CI foi validado localmente: 3 jobs, 9 passos no `seguranca`.

## 6. Adendo de 2026-12-07 — portal do cliente (ADR 0031)
Revisão interna da fatia nova. **Aumenta o escopo do pentest independente**, que continua pendente.

**Superfícies novas**
- `POST /api/v1/portal/invites/redeem`: a primeira rota de escrita **sem sessão** além do login.
  - O token do convite é a credencial: 32 bytes aleatórios, guardado só como SHA-256, vale 72 h e uma vez só.
  - Exige `Origin` da aplicação e tem limite por IP. Toda falha dá a mesma resposta (410).
  - Entra na lista de rotas públicas de `TestEveryRouteEnforcesSessionCSRFAndOrigin`, com o motivo.
- Rotas `/api/v1/portal/*`: só conta de portal; a conta de portal é barrada em todas as rotas da equipe.
- Link de download com propósito próprio (`PurposeCustomerDownload`), que revalida a publicação na hora de baixar.
- Duas tabelas de empresa **sem RLS forçada** (`customer_portal_invites` e `customer_portal_accounts`). Motivo: as
  funções `SECURITY DEFINER` do resgate e da sessão precisam lê-las antes de existir empresa no contexto. As duas
  têm RLS ativa e política; a exceção está nomeada em `TestEveryTableHasRowLevelSecurity`.

**Evidência**
- Go com banco: `TestPortalCustomerSeesOnlyOwnPublishedData`, `TestPortalInviteIsSingleUseHashedAndGuarded` e
  `TestPortalAccountBlockedOnEveryStaffRoute`. Este último percorre todas as rotas: a conta de portal recebe 403 em
  cada rota da equipe, e a equipe recebe 403 nas rotas do portal.
- Conta revogada em Membros perde o acesso na sessão aberta, no novo login e no link já emitido
  (`TestPortalAccountRevokedInMembersLosesAccess`). Resgates simultâneos criam uma conta só
  (`TestPortalInviteConcurrentRedeemCreatesOneAccount`). Mutações detectadas: revogação inócua e convite sem trava.
- Mutações detectadas:
  - barreira da equipe removida;
  - filtro por cliente removido da lista;
  - link sem exigir publicação;
  - download sem revalidar;
  - convite reutilizável, vencido ou revogado aceito.
- Front:
  - o token sai da barra de endereço pelo roteador. Vitest e E2E conferem que ele não fica na URL nem no
    `sessionStorage`; a mutação que tira essa limpeza é detectada;
  - a guarda de rota leva conta de portal ao portal e a equipe ao início, com mutação detectada;
  - E2E `portal.spec.ts` no Chromium, celular, WebKit e Firefox: convite, resgate, login, download com bytes
    iguais, tela da equipe recusada (tela e API 403), link reutilizado recusado, retirada some na hora e nada
    guardado no navegador.

**Fora desta fatia**
- Recuperação de senha da conta de portal: continua N/A, porque depende do provedor de e-mail.
- O convite é entregue pela própria empresa, fora do sistema.
- Exportação: passou a incluir as tabelas do portal, sem o hash do token (`TestPortalDataInTenantExport`). Três
  mutações foram detectadas: hash exportado, tabela ausente e dados cortados.


## 7. Adendo de 2026-12-10 — chamados pelo portal (ADR 0032)
Primeira escrita de texto livre por alguém de fora da empresa. **Também entra no escopo do pentest independente.**

- Superfícies novas: `GET` e `POST /portal/tickets`, `POST /portal/tickets/{id}/messages` (conta de portal) e
  `POST /projects/{id}/tickets/{id}/messages` (equipe). Entram sozinhas no teste que percorre todas as rotas.
- Isolamento (`TestPortalTicketIsolation`): o cliente B não lista, não abre e não escreve no que é do A (404); chamado
  interno não aparece nem recebe mensagem; a equipe não forja a origem "portal"; outra empresa recebe 404.
- Vazamento (`TestPortalTicketConversation`): nota, resolução, próxima ação, prioridade, responsável e nomes da equipe
  não aparecem na resposta ao cliente.
- Abuso (`TestPortalTicketLimits`): 10 chamados ativos por cliente e 20 envios a cada 10 minutos por conta (429). O
  limite é em memória, por processo: com mais de uma instância, vale por instância.
- Banco (`TestPortalTicketDatabaseGuards`): as mesmas regras por SQL, com o papel da aplicação; mensagem sem UPDATE nem
  DELETE; RLS forçada em `ticket_messages`.
- 11 mutações, todas detectadas: filtros de cliente e de origem, projeto não conferido, limites, mensagem em encerrado,
  conversa em chamado interno, texto do cliente alterado e origem forjada.
- O texto do cliente é mostrado com interpolação do Vue, sem HTML.

## 8. Adendo de 2026-12-10 — foto no chamado (ADR 0033)
- Superfícies novas: pedir, concluir e baixar foto (conta de portal) e baixar (equipe), mais dois propósitos de link
  assinado. As rotas entram sozinhas no teste que percorre todas.
- Isolamento (`TestTicketPhotoIsolation`): outro cliente, outra empresa, vendedor e foto pedida por outro chamado são
  recusados.
- Links (`TestTicketPhotoLinksAreRevalidated`): conta revogada não baixa nem envia com link já emitido; link de envio
  não serve para baixar.
- Separação (`TestTicketPhotoFullPath`): a foto não aparece nos documentos, no histórico da venda nem na publicação.
- Abuso (`TestTicketPhotoLimitsAndRejection`): tipo, tamanho, 5 por chamado, checksum, arquivo que não é imagem e chamado
  resolvido.
- Banco (`TestTicketPhotoDatabaseGuards`): as mesmas regras por SQL.
- 13 mutações, todas detectadas. Migration subida, descida e subida.
- Metadados (ADR 0034): a tela remove e o servidor recusa e apaga a foto que chegar com eles
  (`TestTicketPhotoWithLocationIsRefused`, `TestImageIsClean` e `FuzzImageIsClean`).
- Aberto: o antivírus real continua pendente. Os metadados da foto da vistoria também são recusados
  (`TestSurveyPhotoWithLocationIsRefused`); os dos demais documentos da equipe ficam como chegam.

## 9. Adendo de 2026-12-14 — revisão do portal (convite, chamados, fotos, equipamento)
Leitura de código, rota por rota, procurando acesso a dado de outro cliente ou empresa, link reaproveitado e
vazamento de informação. Não substitui o pentest independente.

| Ponto | Resultado |
|---|---|
| Cada rota do portal relê do banco a conta e o cliente e compara com a sessão | OK |
| Consultas do portal (projetos, documentos, chamados, equipamentos, fotos) filtram pelo cliente | OK |
| Links de envio e download revalidam conta, cliente e publicação na hora do uso | OK |
| Arquivo entregue como anexo, tipo da lista permitida, `nosniff`, sem cache | OK |
| Texto do cliente nunca vira HTML na tela (nenhum `v-html`) | OK |
| Cliente não vê nota interna, responsável, prioridade nem nome de quem respondeu | OK |
| Sondagem de e-mail com um único convite | **Corrigido** (ADR 0038): 5 tentativas por convite por hora |
| Limite de 10 chamados abertos conferido sem trava: dois envios simultâneos podem passar de 10 | Aceito: o limite de 20 envios em 10 minutos segura |
| Limites de tentativa na memória de cada processo | Aceito por ora; rever ao rodar mais de uma instância |

Evidência: `TestPortalInviteLimitsEmailProbing` (sabotagem do limite detectada); Go com banco, todos os pacotes.
