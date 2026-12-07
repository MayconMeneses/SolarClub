# ADR 0030 — Release 4: revisão de segurança e testes de regressão

- **Data:** 2026-12-06
- **Status:** Aceita. O gate de dados reais continua **BLOCKED** (pentest independente, antivírus e revisão jurídica)

## Contexto
O Release 4 pede revisão de segurança e testes de regressão. A especificação dá a base:
- §12.1: baseline de segurança e modelo de ameaças por fronteira;
- §13.2, item 8: SAST, SCA, varredura de segredos e SBOM no pipeline;
- §13.4: casos bloqueadores.

O relatório completo está em `docs/security/revisao-release4.md`.

## Decisão
- **Garantia por rota, não por amostra.** O teste `TestEveryRouteEnforcesSessionCSRFAndOrigin` percorre todas as rotas
  do roteador (mais de 50) e exige três coisas:
  - sem sessão: 401;
  - escrita vinda de outra origem: 403, inclusive no login e nos links;
  - escrita com sessão e sem token CSRF: 403.
  - As rotas públicas ficam numa lista fechada e com motivo: health, login e os dois links assinados. Rota nova entra
    no teste sozinha.
- **Nome do download** (F1): termina sempre na extensão do tipo verificado; `fatura.pdf.exe` vira
  `fatura.pdf.exe.pdf`. A outra opção era trocar o nome inteiro, mas isso perderia o nome que a pessoa reconhece.
- **Job `seguranca` no CI**, com versões fixadas:
  - `govulncheck` v1.10.0;
  - `npm audit` das dependências de produção, que reprova em alta ou crítica;
  - Semgrep 1.188.0 (Go, TypeScript, JavaScript e segredos), com `--error`;
  - SBOM CycloneDX do front (`npm sbom`) e da API (`cyclonedx-gomod` v1.12.0), guardado como artefato.
- **Dependências de desenvolvimento:**
  - `cross-spawn` corrigido;
  - ESLint 10.16.0 e typescript-eslint 8.74.0;
  - as 5 moderadas restantes (via `@vue/test-utils`, só nos testes) ficam como risco aceito.
- **Teste intermitente** do login no Vitest: o prazo de espera da navegação subiu para 10 s; a asserção é a mesma.
- **Banco próprio do E2E** (F5): o runner apaga e recria `solar_e2e` a cada execução, com os mesmos papéis e
  permissões de `solar_dev`. O nome é fixo no código para o `DROP` nunca apontar para outro banco, e a URL é derivada
  da de `solar_dev` (o runner para se o formato mudar). A outra opção, limpar `solar_dev` depois de cada execução,
  apagaria dados da demonstração e não daria um ponto de partida limpo.

## Evidência
- SAST: 0 achados em 252 arquivos. A isca prova que as regras disparam (4 achados).
- Segredos: 0, no código e nos 48 commits do histórico.
- `npm audit --omit=dev`: 0 vulnerabilidades.
- Mutações dos testes novos, todas detectadas:
  - sem o middleware de mesma origem: 95 falhas;
  - sem a checagem de CSRF: 53 falhas;
  - sessão sem cookie deixando passar: 95 rotas sem 401;
  - exportação montada fora da sessão: 2 rotas sem 401;
  - sem o ajuste de extensão: 4 falhas;
  - sem a recusa de outro site na exportação: 5 falhas.
- Nas duas mutações de sessão, os handlers sem sessão devolvem 409 ("escolha uma empresa"), sem dado. É uma defesa a
  mais, mas o 401 é a garantia testada.
- **Exportação recusa navegação de outro site** (F6): `Sec-Fetch-Site` igual a `cross-site` ou `same-site` recebe 403,
  antes da sessão e sem auditoria. `same-origin`, `none` e cabeçalho ausente continuam aceitos.
  - O E2E da exportação passou nos 4 navegadores com essa mudança.
- Vitest: 62 PASS em 6 de 6 rodadas.
- Regressão completa (Go com banco, E2E nos 4 navegadores): na seção de evidência do CHANGELOG e da CONTINUIDADE
  desta data.

## Não executado ou bloqueado
- `govulncheck` local: NOT_RUN (barrado pela política de permissões da sessão). O job do CI não teve execução
  observada.
- Pentest independente, antivírus, HSTS com domínio e revisão jurídica: BLOCKED, com o dono.
- Prestador externo, portal do cliente, recuperação de senha e envio retomável: N/A, porque as funções não existem.
