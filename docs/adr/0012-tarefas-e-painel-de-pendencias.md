# ADR 0012 — Tarefas da oportunidade e painel de pendências (provisório)

- **Data:** 2026-11-27
- **Status:** Aceita como **provisória**, continuação do ADR 0011 (sem o Pacote MVP)

## Contexto
O Release 1 pede "timeline, tarefas, documentos e painel de exceções". Documentos dependem de armazenamento de
arquivos (decisão de hospedagem adiada). Tarefas e painel podem ser feitos sobre o que já existe.

## Decisão
- **H15 — Tarefas só em oportunidades** nesta fase (`opportunity_tasks`): título, prazo opcional, responsável,
  aberta/concluída. Tarefas de projeto ficam para quando o projeto tiver fluxo de execução (Release 2+).
- **H16 — Quem vê e mexe nas tarefas** é quem vê e altera a oportunidade (mesmas permissões
  `opportunity.record.*`, posse herdada, H6). O responsável pela tarefa é a pessoa da oportunidade, salvo escolha
  de quem tem escopo de empresa.
- **H17 — Concluir é definitivo**: tarefa concluída não reabre (crie outra). Registro de quando e quem concluiu.
- **H18 — Painel de pendências** é só leitura, calculado na hora a partir dos dados (sem tabela nova), restrito ao
  alcance de quem pede. Tipos:
  - `next_action_overdue`: oportunidade aberta com próxima ação vencida;
  - `next_action_missing`: oportunidade aberta sem próxima ação;
  - `task_overdue`: tarefa aberta com prazo vencido;
  - `proposal_expiring`: versão enviada, não aceita, vencendo em até 7 dias;
  - `proposal_expired`: versão enviada, não aceita, já vencida, com a oportunidade ainda aberta.
  "Hoje" é a data no fuso da empresa (`tenants.timezone`).
- **Timeline:** nesta fase é a lista de atividades da oportunidade. Eventos automáticos (mudança de etapa,
  envio, aceite) ficam na auditoria e entram na timeline numa fase seguinte.

## Consequências
- Migration 00014; contrato 0.5.0.
- O painel aparece no Início para quem tem acesso comercial.
