# ADR 0015 — Tempo real do comercial com filtro por responsável

- **Data:** 2026-11-28
- **Status:** Aceita (continuação dos ADRs 0009 e 0011–0014)

## Contexto
O SSE (ADR 0009) filtrava eventos só por permissão com escopo de empresa. O ADR 0011 deixou o comercial fora do
tempo real porque, com esse filtro, um vendedor (escopo `self`) não receberia nada ou receberia avisos de
oportunidades de colegas.

## Decisão
- Toda ação que grava um evento na timeline (ADR 0014), mais o registro de atividade, grava também
  `opportunity.changed` no outbox, na mesma transação. O **payload interno** do outbox guarda o
  `owner_membership_id` atual; ele nunca sai para o navegador (o evento continua com só `seq`, `type`,
  `aggregate_id`, `occurred_at`).
- A regra de visibilidade do SSE passa a ter `owned`: com escopo de empresa a pessoa recebe todos os avisos; com
  escopo `self`, só os cujo responsável gravado é o próprio membership. Tipo fora do mapa continua negado.
- O navegador trata o aviso como sinal: invalida as consultas comerciais abertas e busca os dados de novo pela API,
  que aplica a autorização de sempre.
- Quem deixa de ser responsável (transferência) não recebe o aviso da transferência; a próxima leitura dele
  responde 404, como em qualquer acesso fora do alcance.

## Evidência
`TestStreamOpportunityChangedRespectsOwnership` (proprietária e vendedor recebem, colega não, responsável não
aparece no evento; mutação sem comparar o membership detectada) e E2E "tempo real: mudança feita pela proprietária
aparece sozinha na tela do vendedor" nos 4 navegadores. Contrato 0.7.1 (descrição do `/events`).
