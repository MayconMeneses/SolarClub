# ADR 0028 — Release 4 provisório: exportação de dados essenciais e da auditoria

- **Data:** 2026-12-04
- **Status:** Aceita como **provisória**

## Contexto
O Release 4 pede "Exportação de dados essenciais e auditoria". A especificação diz pouco além disso:
- matriz §5.4: na linha "Relatórios/exportação", só proprietário e administrador gerenciam (G); os demais papéis têm
  leitura limitada (comercial, técnico, campo);
- §5.2: a autorização vale também para exportação;
- §9.1: importação e exportação podem rodar no River;
- §13.4, caso bloqueador: a empresa A não exporta nada da empresa B.

O armazenamento de produção (Cloudflare R2) ainda espera as chaves do dono (ADR 0025).

## Decisão
- **Download síncrono, sem arquivo guardado.** A API lê e envia na hora um ZIP com um CSV por conjunto. Assim:
  - nenhuma cópia dos dados pessoais da empresa fica em armazenamento;
  - não há prazo, limpeza nem inventário a manter para esse arquivo;
  - funciona hoje em produção, sem depender do R2.
- **Desvio da §9.1:** sem fila. Passa a usar o River quando o volume exigir e o armazenamento estiver ligado.
- **Retrato único:** tudo é lido numa só transação somente leitura em REPEATABLE READ, como a aplicação (`app_runtime`),
  com a RLS isolando a empresa. Nunca com o usuário dono do banco.
- **Auditoria antes do envio:** o registro do pedido é gravado e confirmado antes do primeiro byte. Se a pessoa
  interromper o download, o registro continua. Pedido negado também é auditado.
- **Erro no meio do envio:** depois do primeiro byte não dá mais para mudar o status HTTP. O ZIP fica sem o fechamento
  e chega inválido, e o erro vai para o log.
- **Permissões:**
  - dados: `tenant.data.export` (nova, migration 00030), para proprietário e administrador no escopo da empresa;
  - auditoria: `tenant.audit.read` (00004), dos mesmos papéis. Até aqui ela não tinha uso;
  - exportações limitadas por escopo (comercial, técnico) ficam para depois.
- **Rotas:** `GET /api/v1/exports/data` e `GET /api/v1/exports/audit`. Nada vai na URL. A resposta sai com
  `Content-Disposition: attachment` e `Cache-Control: no-store`; o segundo já vem do middleware de segurança.
- **Formato:**
  - CSV em UTF-8 com BOM, para o Excel abrir certo, separado por vírgula;
  - os valores vêm no formato de texto do PostgreSQL;
  - nomes de arquivo em português; nomes de coluna iguais aos do banco.
  - Proteção contra fórmula: célula que começa com `= + - @`, tabulação ou retorno ganha um apóstrofo na frente.
    Número puro (ex.: `-5`) não muda.
- **O que vai:**
  - empresa, membros (nome e e-mail) e papéis;
  - clientes, contatos e locais;
  - oportunidades, com atividades, eventos e tarefas;
  - propostas, com versões e linhas;
  - projetos, com itens, membros, locais, pendências, fatos e custos;
  - vistorias e checklists (modelos, versões, itens, respostas);
  - instalações, equipe e visitas;
  - equipamentos e eventos;
  - chamados, eventos e ordens de serviço;
  - metadados dos documentos.
  - A auditoria vai num ZIP próprio.
- **O que não vai:**
  - sessões e o hash das senhas;
  - eventos de segurança, que têm acesso separado (§12);
  - outbox, filas, contadores internos;
  - a chave interna de armazenamento dos documentos e os arquivos deles.
- **Não é cópia de segurança.** Restore e o exercício de restore são outro item do Release 4.
- **Tela:** página "Exportação" com dois links comuns (sessão por cookie). A tela não guarda nada no navegador.
  - Os links não usam o atributo `download`: o WebKit de teste do Playwright no Windows nem faz o pedido quando o
    atributo está presente. O `Content-Disposition: attachment` do servidor já transforma o clique em download e a
    página fica onde está, nos quatro navegadores de teste.
  - Atualização de 2026-12-25 (ADR 0050): seguir o link cortava os avisos em tempo real no Firefox e no WebKit, sem
    volta. O clique agora busca o ZIP e o entrega pela memória da aba (`shared/download.ts`), com andamento e erro na
    tela; se a exportação falhar no meio, a pessoa vê o erro em vez de receber um ZIP inválido.

## Evidência
- `TestTenantExports`:
  - vendedor, pós-venda e financeiro recebem 403 nos dados, e o pós-venda também na auditoria; três negações auditadas;
  - o administrador exporta: há 35 conjuntos, cada um com a contagem igual à do banco, o que pega LIMIT esquecido;
  - nenhum id, e-mail ou membro da outra empresa nos arquivos (§13.4);
  - fórmula neutralizada; sem `storage_key` nem senha;
  - uma auditoria de sucesso;
  - a auditoria exportada tem a contagem do banco, inclui as duas exportações e nada da outra empresa.
- `TestNeutralize`: os casos de fórmula e de número.
- Mutações: 8 de 11 detectadas. As 3 sobreviventes são equivalentes:
  - `no-store` removido do handler: o middleware já põe;
  - aceitar escopo menor que a empresa: não há concessão dessas permissões fora da empresa;
  - filtro de empresa removido na auditoria: a RLS barra.
- E2E "exportação de dados":
  - o vendedor não vê o menu e a API devolve 403;
  - o proprietário baixa os dois ZIPs (nome e assinatura `PK`) em Chromium, celular, WebKit e Firefox;
  - a varredura de links confere os links de download pela resposta (200), sem navegar;
  - axe e larguras de 320 a 1920 px.
