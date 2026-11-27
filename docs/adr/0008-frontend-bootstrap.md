# ADR 0008 — Bootstrap do frontend: versões, estado, mesma origem e E2E

- **Data:** 2026-11-27
- **Status:** Aceita (implementação dentro das decisões ADR-002/003/011/012/017/019)

## Versões (exatas, `package-lock.json` versionado, `npm ci`)
Critério: versão estável mais nova com pelo menos 14 dias, conferida no registro npm em 2026-11-26.
Vue 3.5.45 · Vite 8.3.8 · @vitejs/plugin-vue 6.0.10 · vue-router 5.5.0 · Pinia 4.1.0 · @tanstack/vue-query 5.107.1 ·
Tailwind 4.3.5 · Reka UI 2.11.0 · openapi-fetch 0.17.0 · openapi-typescript 7.13.0 · @lucide/vue 1.70.0 ·
Vitest 5.1.0 · @vue/test-utils 2.5.1 · jsdom 31.0.0 · @playwright/test 1.65.0 · vue-tsc 3.3.14.
- **TypeScript 5.9.3**, não 6.x/7.x: `openapi-typescript@7.13.0` exige `typescript ^5.x`; o 7.x (nativo) ainda não
  tem garantia de compatibilidade com o `vue-tsc`. Reavaliar quando o gerador aceitar 6+.
- `lucide-vue-next` foi descontinuado pelo mantenedor; usado `@lucide/vue`.
- Script de instalação do `vue-demi` (dependência do Vue Query) bloqueado pelo npm 11; sem efeito: o build padrão já é Vue 3.

## Componentes — desvio do ADR-012, decidido em 2026-11-27
- Feito: componentes próprios em `src/shared/ui` no padrão shadcn-vue (cva + tailwind-merge) sobre primitivas
  Reka UI (Label, AlertDialog, DropdownMenu: foco preso, Esc, teclado). **Nenhum componente veio do shadcn-vue.**
- Correção de registro: o CLI `shadcn-vue@2.9.0` **tem** modo não interativo (`add -y`, `init --defaults`),
  verificado em 2026-11-27. A justificativa anterior ("CLI interativo") estava errada.
- Pontos a pesar na decisão: o CLI baixa os componentes do registro na hora (dependência de rede) e o próprio CLI
  traz dependências transitivas descontinuadas (`inflight`, `glob@7`); os componentes gerados ficariam iguais em
  forma aos atuais (copiados para o repositório).
- Opções: (a) aceitar os componentes próprios no padrão shadcn-vue; (b) regenerar Button/Input/Label/AlertDialog/
  DropdownMenu com o CLI e adaptar aos tokens.
- **Decisão:** (a). O proprietário delegou a escolha ("faça da melhor forma possível", 2026-11-27). Motivos: mesma
  forma de código que o shadcn-vue geraria, sem dependência de rede nem dependências descontinuadas do CLI, e já
  coberta por testes. Componentes novos seguem o mesmo padrão (cva + Reka UI + tokens); o CLI pode ser usado
  pontualmente (`add -y --dry-run` para conferir a referência) quando um componente complexo justificar.

## Estado e segurança no navegador
- TanStack Query para dados do servidor, só em memória (sem persister); 4xx não é repetido; `clear()` em login,
  logout, troca de empresa e 401.
- Pinia guarda só o token CSRF, em memória; ele é atualizado por toda SessionInfo.
- 401 global volta para a entrada, exceto no login (credencial errada) e na consulta de sessão (tratada pelo guarda).
- Redirecionamento pós-login só para caminho interno (`safeRedirect`).
- Única escrita em storage: `vue-router:scroll` no sessionStorage (posições de rolagem numéricas, sem dado de tela).
  Encontrada pelo E2E; aceita e verificada por teste.
- PWA/Service Worker: **pendente** (só poderá cachear assets públicos estáticos).

## Mesma origem
Dev e E2E: o Vite repassa `/api` e `/health` para a API Go em `127.0.0.1` explícito. `PUBLIC_ORIGIN` da API,
`baseURL` do Playwright e origem do navegador idênticos. Produção: servir SPA e API na mesma origem (decisão de
hospedagem adiada; CSP da SPA será definida junto).

## E2E
`npm run e2e` (e2e/run.mjs): compila a API, migra e cria cenário sintético novo em `solar_dev` (nunca `solar_test`),
faz o build de produção e roda Playwright contra `vite preview` em **HTTPS local** com certificado autoassinado
gerado por execução (script oficial do Go). Motivo: o WebKit para Windows não guarda cookie `Secure` em
`http://localhost` (verificado); não existe modo sem `Secure`. Limites de login elevados só no processo do E2E
(`LOGIN_LIMIT_PER_*`). 3 workers: com 8, navegadores e Argon2id disputaram CPU e o login passou de 5 s (medido:
API sozinha 70 ms em série, ≤ 0,6 s com 8 simultâneos).
