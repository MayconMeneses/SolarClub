# ADR 0010 — PWA online-first, ESLint, CSP e aviso de fim do stream

- **Data:** 2026-11-27
- **Status:** Aceita (Especificação Técnica §2.3 e §6.2; pendências da Fase 3 e do ADR 0009)

## PWA online-first
- **Service worker próprio** (`src/pwa/sw.js`), sem vite-plugin-pwa/Workbox: o plugin de expiração do Workbox grava
  no IndexedDB, e o projeto proíbe qualquer dado da aplicação no armazenamento do navegador. ~45 linhas auditáveis.
- O build gera `dist/sw.js` com a **lista exata** do que pode ser guardado (plugin em `vite.config.ts`): assets
  com hash do build (fontes só dos alfabetos latinos), ícones, manifesto, `offline.html`/`offline.css` e o favicon.
  Nada é gravado em tempo de execução. A versão (hash do worker + arquivos) muda o nome do cache e o `activate`
  apaga os anteriores.
- `/api/*` e `/health` **nunca** passam pelo worker (sem `respondWith`): dados, sessão e o stream SSE vão direto
  para a rede. Navegação vai sempre para a rede; sem rede, mostra `offline.html` estática, nunca uma tela guardada.
- Navegação buscada com `cache: 'no-store'` (2026-11-27): sem isso, offline, o fetch do worker podia responder
  com o `index.html` do cache HTTP e a página offline não aparecia (achado no E2E, analisado pelo trace).
- Sem `skipWaiting`: versão nova espera as abas antigas fecharem (aba aberta não perde os chunks que usa).
- Registro só em produção (`import.meta.env.PROD`), nunca no `vite dev` nem no Vitest.
- Manifesto `standalone`, favicon 32, ícones 192/512, maskable 512 (logo na zona segura) e apple-touch 180,
  gerados do logo provisório do proprietário (`design/logo-provisorio.png`) por `scripts/gen-icons.mjs` (Chromium do
  Playwright, sem dependência nova).
- **Produção (hospedagem adiada):** `sw.js` e `index.html` precisam de `Cache-Control: no-cache`; assets com hash
  podem ser `immutable`. Não verificado.

## ESLint
ESLint 10.14.0 (flat config) com `typescript-eslint` 8.72.2 **com informação de tipos** (`recommendedTypeChecked`:
promessas soltas, `any` inseguro) e `eslint-plugin-vue` 10.12.1 (`flat/recommended`). Regras de formatação de
template desligadas (estilo, não defeito). `npm run lint` com `--max-warnings 0`; passo no CI. Versões ≥ 14 dias
(conferido com `npm view <pacote> time`); `axe-core` fixado em 4.14.0 pelo mesmo motivo.
`npm audit`: 12 avisos moderados, todos em ferramentas de desenvolvimento (minimatch/glob via ESLint e
typescript-eslint; js-beautify via @vue/test-utils, já existente). Nada vai para o bundle. Aceito; reavaliar quando
saírem versões corrigidas com 14 dias.

## CSP e cabeçalhos
O `vite preview` (build servido no E2E) envia `Content-Security-Policy` sem `unsafe-inline`
(`default-src 'self'`, `script-src 'self'`, `style-src 'self'`, `connect-src 'self'`, `worker-src 'self'`,
`manifest-src 'self'`, `img-src 'self' data:`, `object-src 'none'`, `frame-ancestors 'none'`, `base-uri`/`form-action
'self'`), `X-Content-Type-Options: nosniff` e `Referrer-Policy: same-origin`. O E2E falha em qualquer violação de
CSP (evento `securitypolicyviolation` coletado por contexto). Produção repete os valores no servidor de arquivos
quando a hospedagem for definida (não verificado).

## Fim do stream SSE: `session.changed`
O E2E de tempo real, agora em todos os navegadores, achou um defeito real: no WebKit (atrás do proxy do preview), o
`EventSource` da pessoa revogada não percebia o fim da conexão — o servidor encerrou o stream (log), mas a página
não recebeu `error`, e a pessoa continuava vendo a empresa. Correção no servidor e no cliente: antes de encerrar por
mudança na sessão (revogada, expirada, outra empresa, membership inativo), o servidor envia
`event: session.changed` / `data: {}` (sem `id`); o cliente fecha o `EventSource` e recarrega a sessão. No
encerramento do servidor não há o aviso (o navegador reconecta). Contrato 0.3.1. Testado no Go (mutação sem o aviso
falha) e no E2E WebKit. Causa exata do lado do WebKit/proxy: **não determinada**; o aviso explícito independe dela e
também cobre proxies/CDNs que seguram conexões.

## Acessibilidade (axe)
`@axe-core/playwright` 4.14.0, regras WCAG 2.0/2.1/2.2 A e AA, em todas as telas, claro e escuro. Achados reais
corrigidos: (1) botão do menu da conta com `aria-label` diferente do texto visível (WCAG 2.5.3) → nome acessível
"<nome>, menu da conta"; (2) menu modal do Reka escondia o resto da tela com `aria-hidden` mantendo elementos
focáveis → menu não modal (padrão WAI-ARIA de botão de menu). Roda por padrão no motor Chromium (desktop e celular):
no Firefox o axe injetado derruba a página ("Page crashed"; o mesmo teste sem axe passa) e no WebKit cada análise
leva dezenas de segundos. `E2E_AXE_ALL=1` roda nos quatro (WebKit passou assim; Firefox segue sem execução).
