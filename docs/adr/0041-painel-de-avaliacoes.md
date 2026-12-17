# ADR 0041 — Painel das avaliações do atendimento

Situação: provisório, feito em 2026-12-16, continuação da ADR 0040.

## Contexto
Com a ADR 0040 o cliente avalia cada chamado resolvido, mas a equipe só via a nota abrindo chamado por chamado.

## Decisão
- Na página "Chamados de pós-venda", a seção "Avaliação do atendimento" mostra, para o período escolhido
  (30 dias, 90 dias ou 12 meses, contando pela data da avaliação):
  - média com uma casa decimal e total de avaliações;
  - quantas de cada nota, de 5 a 1, em texto (a barra é só enfeite e fica oculta para leitor de tela);
  - média e total por **responsável atual** do chamado;
  - as 100 avaliações mais recentes, com comentário e link para o projeto.
- Rota `GET /api/v1/tickets/ratings?days=30|90|365`, com a permissão e o alcance da lista de chamados
  (`ticket.record.read`): quem tem escopo de empresa vê tudo; quem tem escopo de projeto só vê os projetos a que está
  vinculado; quem não tem a permissão (vendedor, cliente do portal) recebe 403. Outro valor de `days` → 400.
  Contrato 0.26.0.
- Sem tabela nova: tudo sai de `ticket_ratings` com as travas por empresa já existentes.

## Alternativas descartadas
- Período livre (de/até): mais controles sem pedido do dono; três períodos fixos cobrem o uso comum.
- Agrupar pelo responsável na hora da resolução: o sistema não guarda esse dado à parte; o responsável atual é o
  que a equipe vê no chamado. Fica registrado como limite.

## Limites
- "Por responsável" usa o responsável atual: se o chamado mudar de mãos depois, a nota passa a contar para o novo.
- Sem gráfico de evolução por mês e sem exportar o resumo (os dados brutos já estão em `chamado_avaliacoes.csv`).
