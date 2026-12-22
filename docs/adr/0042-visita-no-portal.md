# ADR 0042 — O cliente vê a visita técnica no chamado do portal

Situação: provisório, feito em 2026-12-16, escolha do dono.

## Contexto
A equipe agenda visitas técnicas pela ordem de serviço do chamado (ADR 0027), mas o cliente só sabia da visita se
alguém escrevesse na conversa.

## Decisão
- No chamado do portal aparece "Visita técnica marcada: 03/02/2030 · Tarde" ou "Visita técnica em andamento: …",
  para cada ordem de serviço **agendada ou em andamento** daquele chamado.
- O cliente vê só a data, o período e a situação. Técnico, serviço a fazer, resultado e motivo de cancelamento são da
  equipe: a consulta do portal nem lê essas colunas (`PortalTicketVisits`), e o teste procura esses textos na resposta.
- Campo `visits` em `PortalTicket` (schema `PortalVisit`), contrato 0.27.0. Sem migration: a regra por empresa de
  `work_orders` já vale, e o chamado já é filtrado pelo cliente da conta.

## Alternativas descartadas
- Mostrar o nome do técnico: é dado de funcionário e muda de última hora; fica para o dono decidir.
- Mostrar visitas feitas e canceladas: o texto de resultado e de motivo é interno, e só a situação sem explicação
  confunde mais do que ajuda.

## Limites
- Visita cancelada some do portal sem aviso; a equipe deve escrever na conversa. Resolvido no ADR 0044.
- Agendar visita não acende "Resposta nova" (ADR 0039). Resolvido no ADR 0044.
- Visita com data passada que continua "agendada" segue aparecendo até a equipe atualizar a ordem.
