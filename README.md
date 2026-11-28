# SolarClub — plataforma SaaS para integradoras solares

Sistema para empresas que vendem e instalam energia solar: do primeiro contato com o cliente até o projeto vendido,
com cada empresa enxergando só os próprios dados. "SolarClub" é o nome do repositório; o nome comercial do produto
ainda não foi definido.

> **Estado:** em desenvolvimento. Fundação técnica (Release 0) pronta e o caminho comercial (Release 1) feito em
> versão **provisória**, porque o Pacote de Especificação do MVP ainda não foi entregue (ver
> [ADR 0011](docs/adr/0011-fase4-comercial-provisoria.md) e [ADR 0012](docs/adr/0012-tarefas-e-painel-de-pendencias.md)).
> Todos os dados mostrados abaixo são sintéticos.

## Telas

| Início com pendências | Oportunidade |
|---|---|
| ![Início com o painel de pendências comerciais](docs/images/02-inicio-pendencias.png) | ![Oportunidade com propostas, tarefas e atividades](docs/images/03-oportunidade.png) |

| Proposta (rascunho) | Projeto criado pelo aceite |
|---|---|
| ![Editor de rascunho da proposta com itens e total](docs/images/04-proposta-rascunho.png) | ![Projeto com os itens copiados da versão aceita](docs/images/05-projeto.png) |

| Entrada | Projetos (tema escuro) | Celular |
|---|---|---|
| ![Tela de entrada](docs/images/01-entrar.png) | ![Lista de projetos no tema escuro](docs/images/06-projetos-escuro.png) | ![Lista de oportunidades no celular](docs/images/07-oportunidades-celular.png) |

As imagens são geradas pelo teste `apps/web/e2e/readme-shots.spec.ts` (ver "Atualizar as imagens").

## O que já funciona
- **Acesso:** entrada com sessão segura (cookie `__Host-`, CSRF), várias empresas por pessoa, troca de empresa,
  revogação de acesso com efeito em tempo real.
- **Isolamento entre empresas:** Row-Level Security no PostgreSQL em todas as tabelas de empresa, testado.
- **Permissões:** negar por padrão; o vendedor vê só os próprios clientes, oportunidades, propostas e projetos.
- **Comercial (provisório):** clientes e contatos, leads/oportunidades com etapa, responsável e próxima ação,
  histórico automático (etapas, propostas, documentos, tarefas) junto com as atividades, tarefas, painel de pendências, propostas com versões que não mudam depois de enviadas (garantido pelo
  banco) e aceite que cria o projeto com os mesmos itens e valores. Tudo se atualiza em tempo real, e cada vendedor
  recebe só os avisos das oportunidades dele.
- **App instalável (PWA)** sem guardar dados da empresa no aparelho; acessível (axe WCAG A/AA) e sem rolagem
  lateral de 320 a 1920 px.

- **Documentos:** envio com link de uso único, conferência de checksum e do tipo real, quarentena e verificação no
  worker, download curto; o projeto mostra os documentos da venda. Hoje com armazenamento local; S3 e antivírus de
  verdade dependem da escolha do provedor.

Ainda não: engenharia, campo, financeiro e pós-venda.
Política de privacidade e termos dependem do proprietário.

## Tecnologia
Go (Chi, PGX v5, SQLC, Goose, River) · PostgreSQL 18 com RLS · Vue 3 + TypeScript (Vite, Pinia, TanStack Query,
Tailwind, Reka UI) · OpenAPI 3.1 (contract-first) · SSE · Playwright e Vitest.

## Estrutura
| Caminho | Conteúdo |
|---|---|
| `apps/api` | API Go: `cmd/api` (HTTP), `cmd/worker` (jobs), `cmd/migrate`, `cmd/bootstrap`, `cmd/seed-e2e` |
| `apps/api/db/migrations` | Migrations Goose (fonte da verdade do banco) |
| `apps/api/db/queries` → `db/generated/dbgen` | SQL fonte do SQLC → código gerado (não editar) |
| `apps/api/internal/modules/identity` | Login, sessão, empresas, membros |
| `apps/api/internal/modules/commercial` | Clientes, oportunidades, tarefas, propostas, aceite, projetos |
| `apps/api/internal/platform/*` | Autenticação, autorização, auditoria, banco, eventos (SSE), jobs, HTTP |
| `apps/web` | Frontend Vue 3 (`src/modules/*` por assunto, `e2e/` com Playwright) |
| `contracts/openapi/v1/openapi.yaml` | Contrato da API (tipos Go e TS gerados a partir dele) |
| `docs/adr` | Decisões de arquitetura (0001–0015) |
| `docs/architecture` | ERD, matriz de permissões, checklist |
| `docs/CONTINUIDADE.md` | Estado detalhado, evidências e próximos passos |
| `scripts` | Banco local e execução de testes |

## Começar (Windows, PowerShell)
Pré-requisitos: Go 1.27, Node 24 e PostgreSQL 18 portátil. Passo a passo em
[docs/runbooks/testes-banco.md](docs/runbooks/testes-banco.md) e [docs/runbooks/api-local.md](docs/runbooks/api-local.md).

```powershell
.\scripts\dev-db.ps1 init
```

```powershell
.\scripts\test-db.ps1
```

```powershell
cd apps\web; npm ci; npm run lint; npm test; npm run e2e
```

### Atualizar as imagens do README
```powershell
cd apps\web; $env:E2E_README_SHOTS='1'; npm run e2e -- --project=chromium readme-shots.spec
```

## Regras que não podem ser quebradas
- Tabela com `tenant_id` só é acessada por `database.InTenantTx`; o tenant vem da sessão, nunca do request.
- A aplicação conecta como `solar_app` (sem superuser, sem BYPASSRLS, sem ser dona de tabela).
- Migrations já aplicadas não são editadas; mudança vai em migration nova. Rota nova exige mudança no contrato.
- Sem dados reais de clientes: só dados sintéticos até os gates de segurança.
- Nenhum segredo no repositório (`.env`, senhas e chaves ficam fora; ver `.gitignore`).

## Licença
Código público **apenas para consulta**. Todos os direitos reservados: não é permitido usar, copiar, modificar ou
distribuir sem autorização por escrito do titular. Ver [LICENSE](LICENSE).
