# ADR 0027 — Release 4 provisório, fatia 7b: ordens de serviço do chamado

- **Data:** 2026-12-03
- **Status:** Aceita como **provisória** (segue o ADR 0026)

## Contexto
A especificação só cita as ordens de serviço em três pontos:
- a rota `/tickets/{id}/work-orders` (§8.3, marcada como proposta);
- a entidade `WorkOrder` no domínio de pós-venda, ao lado de `ServiceTicket` e `WarrantyCoverage`;
- o ciclo "pós-venda/manutenção/garantia".

Não há estados, campos nem permissões próprios. O desenho abaixo é provisório e segue os padrões do chamado (ADR
0026) e da agenda de instalação (ADR 0023).

## Decisão
- **Tabela `work_orders` (migration 00029):**
  - chamado obrigatório, sem `project_id` (o projeto vem do chamado);
  - técnico obrigatório, data e período (manhã, tarde ou dia inteiro, como a agenda da instalação);
  - descrição do serviço e, ao terminar, o resultado (ou o motivo do cancelamento) com a hora do término;
  - versão para conflito de edição.
- **Estados, também conferidos por gatilho no banco:**
  - agendada → em execução → concluída; agendada ou em execução → cancelada;
  - concluída e cancelada são finais e exigem o resultado ou o motivo;
  - a ordem começa agendada; chamado e autor não mudam.
- **Relação com o chamado:**
  - chamado resolvido ou fechado não aceita ordem nova nem mudança em ordem (409 `ticket_not_active`);
  - o chamado não pode ser resolvido nem fechado com ordem agendada ou em execução (409 `work_orders_open`). Há um
    gatilho separado no `service_tickets` para isso; o gatilho do 00028 não foi reescrito;
  - toda escrita trava o chamado antes da ordem (chamado → ordem, a mesma ordem do PATCH do chamado). Agendar e
    resolver ao mesmo tempo não passam juntos.
- **Permissões (sem código novo):**
  - agendar e trocar o técnico usam `ticket.record.assign` (proprietário, administrador e pós-venda), porque são
    escolher pessoa, como o responsável do chamado;
  - remarcar, mudar o estado e registrar o resultado usam `ticket.record.write`. Inclui coordenador e técnico interno
    nos projetos vinculados;
  - ler segue `ticket.record.read`: as ordens vêm dentro do chamado.
- **Técnico:** a mesma regra do responsável do chamado (`TicketAssigneeEligible`). Desvincular do projeto o técnico
  de ordem aberta, se ele perderia o acesso, dá 409 `member_assigned`.
- **Trilha única:** os eventos da ordem entram em `ticket_events` com `work_order_id`. São eles: agendada, alterada
  (remarcação ou técnico) e mudança de estado (com o resultado como observação). Na API, os estados da ordem vêm em
  `work_order_from`/`work_order_to`, separados dos estados do chamado.
- **Rotas:**
  - `POST /projects/{id}/tickets/{ticketId}/work-orders`;
  - `PATCH /projects/{id}/tickets/{ticketId}/work-orders/{workOrderId}`, com o estado completo.
  - As duas devolvem o chamado com as ordens, como o restante das rotas de chamado (ADR 0026).
- **Contrato 0.18.0.**
- **Ficam para depois:**
  - mais de um técnico por ordem;
  - prestador externo (depende do e-mail);
  - peças (feitas no ADR 0052) e custo da ordem;
  - assinatura do cliente, fotos e anexos (dependem de armazenamento e antivírus);
  - agenda geral de visitas de pós-venda: feita no ADR 0045;
  - tempo real.

## Evidência
- `TestTicketWorkOrders`:
  - permissões: vendedor 403; técnico agenda 403 e troca técnico 403;
  - técnico elegível: financeiro vinculado e vendedor → 422;
  - validação de período e descrição;
  - remarcação; versão velha 409; pular estado 422;
  - resolver o chamado com ordem aberta → 409;
  - concluir sem resultado → 422; concluída não muda (409);
  - cancelar direto da agendada;
  - desvincular técnico de ordem aberta → 409, e depois de fechada → 204;
  - chamado resolvido não aceita ordem;
  - trilha com 9 eventos e 6 auditorias de ordem;
  - banco como `app_runtime`, uma regra por vez:
    - ordem em chamado resolvido;
    - começar em execução;
    - editar cancelada;
    - pular estado;
    - trocar o chamado;
    - resultado sem concluir;
    - resolver chamado com ordem aberta;
    - evento de ordem sem ordem;
    - apagar ordem (42501).
- Mutações: 19 de 19 detectadas.
  - Nove no handler;
  - duas nas consultas (desvínculo e "ordem aberta");
  - oito no banco: gatilhos e restrições.
- E2E "chamado de pós-venda", estendido:
  - agendar com campos obrigatórios;
  - recusa de resolver com ordem aberta;
  - em execução, resultado exigido, concluída e o histórico;
  - axe e larguras de 320 a 1920 px.
