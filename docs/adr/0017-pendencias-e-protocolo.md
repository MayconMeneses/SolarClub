# ADR 0017 — Release 2 provisório, fatia 2: pendências e protocolo com a distribuidora

- **Data:** 2026-11-29
- **Status:** Aceita como **provisória** (segue o ADR 0016; substituível pelo Pacote MVP)

## Contexto
O Release 2 pede protocolos e pendências com a distribuidora como registros acompanháveis, sem envio automático a
portais. Regra de pronto: "pendência tem responsável, estado, fonte e próxima ação". A Especificação também separa
fatos que costumam ser confundidos: aprovado pela distribuidora, conectado, comissionado e entregue.

## Decisão
- **`project_pendings`** (migration 00019): título, fonte (`utility`, `customer`, `internal`, `supplier`,
  `other`), responsável, estado (`open`, `waiting_external`, `resolved`, `cancelled`), próxima ação com data,
  protocolo, observação de fechamento e versão.
  - Aberta ou aguardando terceiro **exige** próxima ação e data.
  - Aguardando a distribuidora **exige** número de protocolo.
  - Fechada tem data de fechamento.
  - As três regras são CHECKs no banco (última barreira, testada direto como `app_runtime`) e validações na API
    (422 com o campo).
- **H26 — Fechamento definitivo:** resolvida ou cancelada não volta (409 `pending_closed`), como as tarefas (H17).
  Se o problema voltar, abre-se uma pendência nova; o histórico não é reescrito.
- **Alteração com estado completo e versão** (`PATCH` com todas as chaves, como a oportunidade): versão diferente →
  409 `version_conflict`. Sem exclusão pela aplicação (não há `DELETE` concedido).
- **H27 — Permissões:** `project.pending.read` (empresa; vendedor `self`; engenharia e coordenação de instalação
  `project`), `project.pending.write` (empresa, menos vendedor; engenharia e coordenação `project`) e
  `project.fact.record` (proprietário, administrador e engenharia `project`). O alcance é o mesmo dos projetos
  (ADR 0016): fora dele → 404.
- **H28 — Responsável:** sem indicação, é quem cria. Pode ser qualquer membro ativo da empresa. Se a pessoa não
  alcança o projeto (sem vínculo), não vê a pendência que é dela: vincular continua sendo decisão de quem gerencia.
  Restringir aos vinculados fica para o Pacote MVP.
- **`project_facts`:** fato externo com data (não futura), fonte e protocolo, um por tipo e por projeto (repetido →
  409 `fact_already_recorded`).
  - Só inclusão: **não há correção pela API**. Um registro errado exige correção administrativa, fora da aplicação.
  - Nesta fase o contrato aceita só `utility_approved`. `connected`, `commissioned` e `delivered` existem no banco
    como fatos separados, reservados para as fases de instalação e entrega.
  - Evidência por **documento verificado** fica para a fatia 4, quando a engenharia passar a ver documentos do
    projeto. Hoje a evidência é fonte mais protocolo.
- **Atrasadas:** `GET /project-pendings/overdue` com os mesmos filtros de alcance da lista de projetos e "hoje" no fuso
  da empresa. A tela mostra em **Projetos**, não no painel comercial, porque a engenharia não entra no comercial.
- Sem tempo real para pendências nesta fase (o SSE cobre só o escopo "self", ADR 0015).

## Evidência
- `TestProjectPendingsAndFacts` cobre:
  - 422 sem próxima ação, sem data, sem protocolo ou com responsável inválido;
  - vendedor só lê;
  - conflito de versão e fechamento definitivo;
  - atrasadas por alcance (proprietária 2, engenharia 1, vendedor 1);
  - fato com evidência, tipo reservado recusado e repetição 409;
  - desvincular corta o acesso, auditoria e grants da coordenação;
  - CHECKs e `DELETE`/`UPDATE` negados como `app_runtime`.
- Mutação: ignorar o filtro de vínculo nas atrasadas faz o teste falhar.
- E2E: a engenharia cria, recebe a validação, registra o protocolo, registra a aprovação e vê a atrasada em Projetos
  (axe sem violações); o vendedor lê sem formulário.
- Contrato 0.9.0.
