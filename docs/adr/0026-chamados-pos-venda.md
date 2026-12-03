# ADR 0026 — Release 4 provisório, fatia 7a: chamados de pós-venda

- **Data:** 2026-12-03
- **Status:** Aceita como **provisória** (segue os ADRs 0016, 0023 e 0024)

## Contexto
O que resta do Release 3 depende do dono: prestador externo (e-mail) e comissionamento/dossiê (R2 e antivírus).
O Release 4 da especificação ("Pós-venda básico e endurecimento") pede:
- ticket vinculado a projeto, site ou ativo;
- histórico de evento e próxima ação;
- exportação, restore e revisão de segurança (fatias seguintes).

A §11.4 define os estados: OPEN → TRIAGED → ASSIGNED → WAITING_CUSTOMER / WAITING_PART / IN_PROGRESS → RESOLVED → CLOSED.
A §10.4 pede `service_tickets` com abertura, ativo/projeto, prioridade, status e próxima ação, e trilha imutável.
A especificação diz que SLA interno é diferente de garantia, e que o software registra a cobertura, mas não decide
a validade jurídica dela. Garantia e RMA avançados são P1.

## Decisão
- **Tabelas (migration 00028):**
  - `service_tickets`: projeto obrigatório; equipamento opcional, que precisa ser do mesmo projeto e estar instalado
    na abertura; título, descrição, canal de recebimento e prioridade; responsável; próxima ação com data; resolução.
  - `ticket_events`: trilha do chamado. A aplicação só pode ler e incluir (sem UPDATE/DELETE).
- **Site:** enquanto houver um site por projeto (ADR 0019), o vínculo com o projeto cobre o site. Não há `site_id`.
- **Estados (§11.4), também conferidos por gatilho no banco:**
  - aberto → triado → atribuído → aguardando cliente / aguardando peça / em atendimento (livres entre si) → resolvido
    → fechado;
  - do "atribuído" em diante, precisa haver responsável;
  - enquanto ativo, precisa haver próxima ação com data; resolvido e fechado não têm próxima ação;
  - resolvido e fechado exigem a resolução;
  - fechado é definitivo: nada muda.
- **Desvios da §11.4, registrados aqui:**
  - qualquer estado ativo pode ir direto a "resolvido". Chamado inválido ou duplicado é resolvido com o motivo, sem
    estado "cancelado" novo. Resolver exige responsável (API e banco), mesmo vindo de "aberto" ou "triado";
  - "resolvido" pode voltar a "em atendimento" (reabertura). A resolução sai, e a trilha guarda as duas.
- **Permissões (matriz §5.4, linha "Ativos/garantia/RMA"):**
  - `ticket.record.read` e `ticket.record.write`: proprietário, administrador e pós-venda (empresa); coordenador de
    instalação e técnico interno (projetos vinculados).
  - Definir o responsável usa `ticket.record.assign`, que já existia (00004): proprietário, administrador e pós-venda.
  - Vendedor, engenharia e financeiro não veem chamados.
- **Responsável:** membro ativo com `ticket.record.write` no escopo da empresa (pós-venda), ou com essa permissão no
  escopo de projeto e vinculado ao projeto. Vinculado sem a permissão (engenharia, financeiro) não pode, porque não
  veria o chamado. Desvincular do projeto quem é responsável por chamado ativo e perderia o acesso → 409
  `member_assigned`. Fechado não muda de responsável; resolvido ainda muda, para permitir a reabertura.
- **Rotas:** seguem o padrão do repositório (ADR 0023), aninhadas no projeto, mais uma lista geral:
  - `GET/POST /projects/{id}/tickets`, `GET/PATCH /projects/{id}/tickets/{ticketId}`,
    `PUT /projects/{id}/tickets/{ticketId}/assignee`;
  - `GET /tickets`: chamados ativos no alcance da pessoa, por prioridade e data.
  - A §8.3 propõe `/tickets/{id}` no topo e avisa que é proposta. O aninhamento reaproveita a conferência de alcance
    do projeto (`inProject`).
- **Sem custo e sem garantia no chamado.** "Custo do ticket" (matriz §5.4) fica para quando houver custo ligado a
  chamado. Nenhum texto da tela fala em "garantia".
- **Ficam para depois:** ordens de serviço (`/tickets/{id}/work-orders`, fatia 7b), SLA com prazos, tempo real
  (outbox/SSE) dos chamados, anexos e contato do cliente no chamado.

## Evidência
- `TestServiceTickets`:
  - permissões: vendedor 403; técnico sem vínculo 404; pós-venda alcança pela empresa;
  - validação de título, data e equipamento (inexistente ou anulado → 422);
  - transições, responsável exigido, resolução exigida, versão velha (409), fechado definitivo (409);
  - elegibilidade do responsável e bloqueio ao desvincular;
  - financeiro vinculado ao projeto não é elegível; resolvido aceita responsável, fechado não;
  - reabertura limpa a resolução;
  - trilha com 11 eventos e 11 auditorias;
  - banco como `app_runtime`: reabrir fechado, editar fechado, alterar ou apagar a trilha, apagar chamado.
- `TestServiceTicketsDatabaseAndReach`:
  - lista geral: pós-venda vê tudo; técnico só o projeto vinculado; outra empresa 404; atraso calculado;
  - banco: começar fora de "aberto", equipamento de outro projeto, pular estado, ativo sem próxima ação, atribuído
    sem responsável, resolvido sem resolução, trocar o projeto;
  - chamado resolvido direto do "aberto": exige responsável; com ele, resolve e reabre.
- Mutações: 15 de 15 detectadas (sete no handler, quatro nas consultas, quatro no gatilho). A primeira rodada pegou
  11 de 12; o teste "editar fechado" foi incluído para a regra "fechado é definitivo" do gatilho.
- E2E "chamado de pós-venda" em Chromium, celular e WebKit: abertura com equipamento, triagem, responsável exigido,
  resolução exigida, fechamento e a lista geral; axe claro e escuro; sem rolagem horizontal de 320 a 1920 px.
