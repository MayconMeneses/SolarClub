# Checklist dos 20 itens — aplicação autenticada (revisado em 2026-11-27, após PWA/axe/CSP e Fase 4 provisória)

Contexto: isto é a **aplicação SaaS autenticada**, não um site público. Itens de site público (indexação,
compartilhamento, analytics) não se aplicam a ela e serão tratados na landing page comercial, quando existir.

| # | Item | Estado | Evidência / motivo |
|---|---|---|---|
| 1 | Política de privacidade | **Pendente** | Depende do papel controlador/operador (revisão jurídica, Especificação §12.3). Insumo pronto: `docs/legal/inventario-de-dados.md` (o que o sistema coleta hoje). Link no rodapé quando houver texto aprovado. |
| 2 | Termos de uso | **Pendente** | Idem; texto jurídico do proprietário. |
| 3 | CTA limpa | OK | Uma ação principal por tela (Entrar; escolher empresa; Revogar só com confirmação). Inspeção das telas e E2E. Fase 4: uma ação principal por formulário (Cadastrar cliente, Cadastrar lead, Criar proposta, Enviar versão, Registrar aceite); envio e aceite pedem confirmação. |
| 4 | FAQ | Não se aplica | App interno; ajuda contextual nas telas ("Esqueceu a senha? Peça ao administrador…"). |
| 5 | robots.txt | Não se aplica | App autenticado não deve ser indexado; `<meta name="robots" content="noindex, nofollow">` no index.html. |
| 6 | sitemap.xml | Não se aplica | Sem páginas públicas indexáveis. |
| 7 | 404 personalizado | OK (parcial) | Página própria com caminho de volta (E2E `endereço inexistente mostra 404`). Status HTTP 404 real depende do servidor de produção da SPA (hospedagem adiada): **não verificado**. |
| 8 | Texto alternativo | OK | Ícones decorativos com `aria-hidden`; marca com texto visível; sem imagens de conteúdo. |
| 9 | Analytics | Não se aplica / proibido | Especificação §6.2: sem scripts de terceiros em áreas autenticadas. E2E confere que toda requisição vai para a própria origem. |
| 10 | Meta título | OK | Título por rota (`Entrar · Operação solar`, `Membros · …`). Telas comerciais têm título por tipo de tela (`Cliente`, `Proposta`…), não pelo nome do registro. |
| 11 | Meta descrição | Não se aplica | Página não indexável. |
| 12 | Open Graph / Twitter Card | Não se aplica | Links do app não são compartilhados publicamente; evita vazar nome de empresa em prévias. |
| 13 | Favicon | OK | `icons/favicon-32.png` (aba, do logo provisório), `apple-touch-icon.png` 180 (atalho iOS), manifesto com 192, 512 e maskable 512 (app). E2E confere que o manifesto e cada ícone respondem 200. |
| 14 | URL canônica | Não se aplica | Página não indexável. |
| 15 | Consentimento de cookies | Não se aplica | Só o cookie de sessão estritamente necessário (`__Host-session`, HttpOnly). Nenhum cookie não essencial. E2E confere que é o único cookie e que o Cache Storage só tem arquivos públicos do build. Registrar na política de privacidade (item 1). |
| 16 | Versão mobile | OK | E2E no projeto `mobile` (360×780): todos os fluxos. Sem rolagem horizontal em 320, 360, 768, 1366 e 1920 px na entrada e no início (E2E, 4 navegadores). Alvos de toque ≥ 44 px nos botões e campos. Demais telas: não medidas em todas as larguras. Fase 4: E2E comercial sem rolagem horizontal em 320, 768, 1366 e 1920 px (Chromium) e 360 px (celular), nas telas de cliente, oportunidade, rascunho e projeto; achado corrigido: tabela do rascunho alargava a página no celular. |
| 17 | Acessibilidade | OK (parcial) | axe-core (WCAG 2.0/2.1/2.2 A e AA) em todas as telas, claro e escuro, sem violações (Chromium desktop e celular; WebKit uma vez com `E2E_AXE_ALL=1`; Firefox **não executado**: o axe derruba a página no Playwright). Dois achados reais corrigidos (nome do botão do menu, menu modal com `aria-hidden`). Contraste AA por teste; login só por teclado (E2E). Leitor de tela real: **não verificado**. Fase 4: axe nas telas de clientes, cliente, oportunidade, rascunho e projeto (claro/escuro, Chromium desktop e celular); achado corrigido: tabelas roláveis sem acesso por teclado (`scrollable-region-focusable`). Firefox: PASS (todas as telas, claro e escuro). |
| 18 | Formulários testados | OK | Login: campos vazios, senha errada, sucesso (Vitest + E2E); 401/429/503/rede com mensagens próprias (Vitest). Fase 4: E2E comercial envia de verdade todos os formulários (caminho feliz) e testa um caminho de erro na tela (enviar sem validade); validações e conflitos da API cobertos nos testes Go. Envio de arquivo: E2E envia PDF sintético de verdade (caminho feliz até o download) e um arquivo falso recusado; erros de tipo, tamanho, link e checksum nos testes Go. |
| 19 | Links quebrados | OK (parcial) | Links internos são rotas do router cobertas pelo E2E; não há links externos. Sem varredura automatizada. |
| 20 | Desempenho | OK (parcial) | E2E `perf.spec.ts` (Chromium, build local, sem limitação de rede/CPU): LCP, CLS e peso transferido da entrada com orçamento (LCP < 2,5 s, CLS < 0,1, < 400 KB) — valores na seção 11 da CONTINUIDADE. Service worker guarda os assets públicos (visitas seguintes sem rede para JS/CSS/fontes). Lighthouse e dados de campo: **não medidos**. |
