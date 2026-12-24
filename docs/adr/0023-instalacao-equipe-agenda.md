# ADR 0023 — Release 3 provisório, fatia 6a: instalação, equipe, agenda e exceção autorizada

- **Data:** 2026-12-01
- **Status:** Aceita como **provisória** (segue os ADRs 0016 e 0022)

## Contexto
O Release 3 da especificação ("Campo e entrega") pede:
- agenda;
- equipe interna e externa, com escopo temporário;
- registro de campo com checklist, fotos e seriais;
- comissionamento.

A §11.3 define os estados da instalação. A invariante 6 diz que a conclusão exige a evidência mínima de checklist
versionado, salvo exceção autorizada com motivo e auditoria. Essa invariante ficou NOT_RUN no ADR 0022.

Divisão do Release 3: **6a (este ADR)** traz instalação, equipe interna, agenda e o portão de conclusão com exceção.
As fatias seguintes dependem de decisões do dono:
- prestador externo com convite e validade: e-mail adiado;
- seriais;
- comissionamento e dossiê: armazenamento S3 BLOCKED.

## Decisão
- **Tabelas (migration 00026, nomes da §10.4):**
  - `installations`;
  - `installation_assignments` (equipe);
  - `installation_visits` (dias de campo por período: manhã, tarde, dia inteiro).
  - **Uma instalação ativa por projeto:** índice parcial; concluída ou cancelada não conta, então uma nova pode ser
    planejada depois.
- **Estados (§11.3) até a conclusão:**
  - planejada → equipe confirmada → material conferido → em campo ↔ bloqueada → concluída;
  - cancelada a partir de qualquer estado não final;
  - concluída e cancelada são definitivas.
  - Equipe confirmada exige equipe.
  - "Material conferido" registra quem e quando. Não há módulo de materiais.
  - Bloqueada exige motivo, que sai ao voltar a campo.
  - Cancelada exige motivo.
  - O banco confere as mesmas transições por gatilho.
  - Comissionada e entregue são fatos separados na especificação e ficam para a fatia de comissionamento. Não são
    alcançáveis agora.
- **Equipe:**
  - só pessoa vinculada ao projeto (422 na API, gatilho no banco);
  - equipe confirmada não fica vazia (409 `team_empty`);
  - desvincular do projeto quem está na equipe de instalação em andamento → 409 `member_assigned`.
- **Agenda:** `GET /agenda` traz os dias de campo das instalações em andamento, de hoje a 30 dias (até 92). O
  alcance é o de `project.record.read`:
  - empresa vê tudo;
  - vendedor vê os projetos das próprias vendas;
  - escopo de projeto vê os projetos vinculados.
  - Desde o ADR 0045, a agenda traz também as visitas de pós-venda e a equipe de cada instalação.
- **Checklist ligado à instalação:** `installation_id` opcional em `project_checklists`. Só instalação do mesmo
  projeto e em andamento. O gatilho do checklist foi reescrito a partir do corpo da 00025.
- **H40 — Portão da conclusão (invariante 6), na API e no gatilho:**
  - concluir exige pelo menos um checklist ligado concluído e nenhum aberto;
  - checklist aberto → 409 `checklist_incomplete`;
  - nenhum checklist concluído → 409 `checklist_missing`.
- **H39 — Exceção autorizada:** `POST .../exception`.
  - Permissão própria `project.installation.exception`, exigida com escopo de empresa (proprietário e
    administrador).
  - Motivo de 10 a 1000 caracteres (CHECK no banco).
  - Só em campo ou bloqueada.
  - Guarda quem concluiu e quando, com auditoria própria `project.installation.exception`.
  - **Decisão:** os checklists abertos ligados à instalação são cancelados na mesma transação, como no cancelamento
    da vistoria. O banco recusa concluir com checklist aberto mesmo por exceção.
  - Cancelar a instalação também cancela os checklists abertos ligados a ela.
- **H38 — Quem conduz:** `project.installation.write`.
  - Proprietário e administrador: escopo de empresa.
  - Coordenador de instalação: só projetos vinculados.
  - O técnico interno não conduz a instalação; continua aplicando e respondendo checklist (ADR 0022).
  - A leitura segue `project.record.read`.
- **Para a fatia 6b (achado):**
  - `authorization.Load` já respeita `expires_at` e `revoked_at` da atribuição de papel.
  - O escopo da atribuição limita o alcance.
  - `scope_id` não é usado: o projeto é decidido pelo vínculo (`project_members`).
  - O prestador externo com validade pode se apoiar nisso, mas o convite depende de e-mail.

## Evidência
- `TestInstallationLifecycle` cobre:
  - **Acesso:**
    - coordenador sem vínculo → 404;
    - vendedor e engenharia não planejam (403);
    - uma ativa por projeto.
  - **Estados e equipe:**
    - equipe vazia e pessoa sem vínculo;
    - pular etapa → 409;
    - equipe confirmada não esvazia;
    - desvincular quem está na equipe → 409;
    - material com quem e quando;
    - bloqueio exige motivo, que sai ao retomar;
    - versão velha → 409.
  - **Agenda:**
    - dia repetido → 409;
    - remover dia;
    - agenda da engenharia vinculada, do vendedor e da proprietária;
    - `days` inválido → 400;
    - concluída sai da agenda.
  - **Conclusão e exceção:**
    - concluir sem checklist → `checklist_missing`; com checklist aberto → `checklist_incomplete`;
    - exceção negada ao coordenador, a quem só conduz a instalação com escopo de empresa (papel próprio) e a quem tem
      a exceção só no escopo de projeto (papel próprio);
    - motivo curto → 422;
    - exceção conclui, cancela o checklist aberto e grava auditoria.
  - **Depois de concluída e caminhos completos:**
    - concluída não muda nem recebe agenda;
    - cancelar exige motivo e cancela o checklist;
    - checklist em instalação cancelada → 409;
    - caminho normal com checklist concluído e foto verificada.
  - **Banco, como `app_runtime`:**
    - confirmar sem equipe, equipe sem vínculo;
    - concluir sem checklist nem exceção, exceção curta, concluir com checklist aberto mesmo por exceção;
    - voltar a planejada, mexer em concluída, agenda em concluída;
    - apagar (sem permissão).
- **Dez mutações detectadas.** Três não eram detectadas na primeira versão do teste (exceção sem a permissão
  própria, exceção no escopo de projeto, checklist aberto só no banco). Foram acrescentados papéis próprios no teste
  e o teste direto no banco.
  - Portão da conclusão: checklist aberto (API e banco), sem checklist (API e banco).
  - Exceção: sem a permissão própria, no escopo de projeto, motivo curto.
  - Coordenador sem vínculo.
  - Equipe vazia (banco) e equipe sem vínculo (banco).
- **E2E:**
  - a proprietária vincula a engenharia, planeja, inclui na equipe, passa pelos estados e agenda o dia;
  - a engenharia vê o dia na Agenda;
  - concluir sem checklist é barrado;
  - a exceção exige motivo, tem confirmação e aparece no histórico;
  - o vendedor só lê;
  - axe na instalação e na agenda.
- Suíte Go completa aprovada; E2E completo: 62 + 21 = 83 aprovados (Chromium, celular e WebKit; depois Firefox).
- Contrato 0.15.0.
