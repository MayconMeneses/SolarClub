# ADR 0040 — O cliente avalia o atendimento pelo portal

Situação: provisório, feito em 2026-12-15, pedido do dono. Migration 00035.

## Contexto
A empresa não tinha como saber, pelo sistema, se o cliente ficou satisfeito com o atendimento pós-venda.

## Decisão
- No chamado **resolvido** (o que o portal mostra como "Resolvido": resolvido ou fechado), o cliente dá uma nota de
  1 a 5 ("1 — Muito ruim" a "5 — Muito bom") e, se quiser, um comentário de até 1000 caracteres.
- **Uma avaliação por chamado**, de qualquer conta do cliente; ela não muda nem some (a aplicação só pode incluir).
  Segunda tentativa → 409 `already_rated`; chamado ainda em atendimento → 409 `ticket_not_resolved`.
- A avaliação guarda a **data da resolução avaliada**. Se o chamado for reaberto, ela continua, e a equipe vê a que
  resolução se refere; não há segunda avaliação.
- A equipe vê "Avaliação do cliente: 4 de 5" e o comentário no chamado do projeto.
- No banco também: só chamado do portal, resolvido ou fechado, avaliado por conta de portal do próprio cliente.
- Conta no limite de envios do portal (é um envio) e é auditada.
- Entra na exportação de dados essenciais (`chamado_avaliacoes.csv`): é dado do cliente.

## Alternativas descartadas
- Estrelas sem texto: dependem só de cor e forma; botões de opção com o texto da nota são acessíveis e cabem no celular.
- Permitir mudar a nota: a avaliação deixaria de valer como registro do que o cliente disse na hora.
- Uma avaliação por resolução: mais complexo; reabertura é rara e a data da resolução avaliada já fica guardada.

## Evidência
Ver o CHANGELOG de 2026-12-15.

## Limites
- Sem painel de médias por período ou por técnico (pode vir depois, a partir destes dados).
- Chamado aberto pela equipe (telefone, WhatsApp) não é avaliado: o cliente não o vê no portal.
