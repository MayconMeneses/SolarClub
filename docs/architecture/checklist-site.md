# Checklist dos 20 itens — aplicação autenticada (Fase 3, 2026-11-27)

Contexto: isto é a **aplicação SaaS autenticada**, não um site público. Itens de site público (indexação,
compartilhamento, analytics) não se aplicam a ela e serão tratados na landing page comercial, quando existir.

| # | Item | Estado | Evidência / motivo |
|---|---|---|---|
| 1 | Política de privacidade | **Pendente** | Depende do papel controlador/operador (revisão jurídica, Especificação §12.3). Link no rodapé quando houver texto aprovado. |
| 2 | Termos de uso | **Pendente** | Idem; texto jurídico do proprietário. |
| 3 | CTA limpa | OK | Uma ação principal por tela (Entrar; escolher empresa; Revogar só com confirmação). Inspeção das telas e E2E. |
| 4 | FAQ | Não se aplica | App interno; ajuda contextual nas telas ("Esqueceu a senha? Peça ao administrador…"). |
| 5 | robots.txt | Não se aplica | App autenticado não deve ser indexado; `<meta name="robots" content="noindex, nofollow">` no index.html. |
| 6 | sitemap.xml | Não se aplica | Sem páginas públicas indexáveis. |
| 7 | 404 personalizado | OK (parcial) | Página própria com caminho de volta (E2E `endereço inexistente mostra 404`). Status HTTP 404 real depende do servidor de produção da SPA (hospedagem adiada): **não verificado**. |
| 8 | Texto alternativo | OK | Ícones decorativos com `aria-hidden`; marca com texto visível; sem imagens de conteúdo. |
| 9 | Analytics | Não se aplica / proibido | Especificação §6.2: sem scripts de terceiros em áreas autenticadas. E2E confere que toda requisição vai para a própria origem. |
| 10 | Meta título | OK | Título por rota (`Entrar · Operação solar`, `Membros · …`). |
| 11 | Meta descrição | Não se aplica | Página não indexável. |
| 12 | Open Graph / Twitter Card | Não se aplica | Links do app não são compartilhados publicamente; evita vazar nome de empresa em prévias. |
| 13 | Favicon | OK (parcial) | `favicon.svg`. Ícones de app (PWA, apple-touch) ficam com o PWA: **pendente**. |
| 14 | URL canônica | Não se aplica | Página não indexável. |
| 15 | Consentimento de cookies | Não se aplica | Só o cookie de sessão estritamente necessário (`__Host-session`, HttpOnly). Nenhum cookie não essencial. E2E confere que é o único cookie. Registrar na política de privacidade (item 1). |
| 16 | Versão mobile | OK | E2E no projeto `mobile` (360×780): todos os fluxos. Sem rolagem horizontal em 320, 360, 768, 1366 e 1920 px na entrada e no início (E2E, 4 navegadores). Alvos de toque ≥ 44 px nos botões e campos. Demais telas: não medidas em todas as larguras. |
| 17 | Acessibilidade | OK (parcial) | Contraste AA medido por teste nos dois temas (30 casos); foco visível; rótulos em todos os campos; login só por teclado (E2E); diálogo e menu com Reka (foco preso). Sem auditoria com leitor de tela nem axe: **não verificado**. |
| 18 | Formulários testados | OK | Login: campos vazios, senha errada, sucesso (Vitest + E2E); 401/429/503/rede com mensagens próprias (Vitest). |
| 19 | Links quebrados | OK (parcial) | Links internos são rotas do router cobertas pelo E2E; não há links externos. Sem varredura automatizada. |
| 20 | Desempenho | OK (parcial) | Medido: carga inicial 60 KB gzip (JS+CSS), total 110 KB; fonte só no subconjunto usado (~47 KB). Core Web Vitals/Lighthouse **não medidos** (MCP do Chrome DevTools não conectou). |
