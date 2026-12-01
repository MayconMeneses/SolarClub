# ADR 0022 — Release 2 provisório, fatia 5b: checklist aplicado ao projeto e respostas

- **Data:** 2026-12-01
- **Status:** Aceita como **provisória** (segue os ADRs 0019, 0020 e 0021)

## Contexto
A fatia 5a (ADR 0021) criou modelos de checklist versionados. Esta fatia cumpre o que ficou prometido nos ADRs 0020 e
0021: aplicar o checklist ao projeto, registrar respostas auditáveis, ligar foto como evidência e exigir o checklist
na vistoria.

## Decisão
- **Aplicar (migration 00024, `project_checklists`):**
  - fixa a última versão publicada de um modelo ativo;
  - publicar versão nova do modelo depois disso não muda o checklist aplicado;
  - modelo arquivado → 409 `template_archived`;
  - modelo sem versão publicada → 422.
  - **Vínculo opcional com vistoria:** só vistoria agendada do mesmo projeto (409 `survey_closed` para vistoria
    encerrada). O banco confere o mesmo por gatilho.
- **Respostas (`checklist_responses`):**
  - uma por item, com exatamente um valor do tipo do item (conferência, texto ou foto);
  - guarda quem respondeu e quando;
  - limpar a resposta é mandar tudo null.
  - **Decisão: guardar a resposta atual (upsert), sem histórico de valores na tabela.** Cada mudança gera evento de
    auditoria (`project.checklist.answer`: quem, quando, qual checklist). O valor anterior não fica guardado, e o
    checklist concluído não muda mais. Se for preciso histórico de valores, ele entra como tabela só de inclusão,
    sem mudar o contrato.
- **Foto como evidência:**
  - só documento "foto do local" **verificado** da oportunidade de origem do projeto (422 `evidence_invalid`);
  - a regra vale na API e no gatilho do banco;
  - na conclusão a evidência é conferida de novo.
  - Hoje "verificado" é estado final pela aplicação. Mesmo assim a reconferência foi coberta: a migration 00025
    leva a mesma regra ao gatilho do banco, e o teste simula a foto perdendo a validade (ver Evidência).
- **Concluir:**
  - exige todos os obrigatórios respondidos, e conferência obrigatória precisa estar marcada como feita
    (422 `required_items`);
  - concluído ou cancelado é definitivo (409 `checklist_closed`; gatilho no banco).
- **H37 — Vistoria:** com checklist aberto ligado a ela, a vistoria não fica realizada (409 `checklist_incomplete`).
  Cancelar a vistoria cancela, na mesma transação, o checklist aberto ligado a ela. O gatilho
  `site_surveys_checklist_gate` garante as duas coisas no banco. Vistoria sem checklist segue como antes.
- **H36 — Quem aplica e responde:** `project.checklist.write`.
  - Escopo de empresa: proprietário, administrador e gestor comercial.
  - Escopo de projeto (só projetos vinculados): engenharia, coordenador de instalação e técnico interno.
  - A leitura segue `project.record.read`; o vendedor da venda lê.
- **NOT_RUN — invariante 6 / §11.3:** "exceção autorizada com motivo e auditoria" trata da conclusão da instalação,
  que ainda não existe. Não foi criado estado de instalação para cumprir a regra. **Atualização:** coberta pelo
  ADR 0023 (instalação com portão de conclusão e exceção autorizada).

## Evidência
- **Cobertura complementar (2026-12-01):**
  - `TestChecklistCompletionRechecksEvidence`: a foto respondida perde a validade (simulado desligando o gatilho de
    documentos só no preparo) e a conclusão é recusada na API (422) e no banco (23514). Duas mutações detectadas.
  - `TestChecklistRoles` (H35 e H36 fixados por teste):
    - o gestor comercial não lista nem cria modelos, mas aplica checklist sem vínculo;
    - o financeiro lê, mas não aplica;
    - técnico interno e coordenador de instalação: 404 sem vínculo; vinculados, aplicam e respondem.
    - Quatro mutações detectadas.
  - **axe no WebKit** com `E2E_AXE_ALL=1` nas telas de checklist e no teste da engenharia: sem violações. Só nesse
    modo o tempo-limite do teste da engenharia dobra; as rodadas padrão não mudam.
- `TestProjectChecklistFlow` cobre:
  - engenharia sem vínculo → 404;
  - vendedor não aplica (403), mas lê;
  - modelo só com rascunho → 422; arquivado → 409;
  - a versão continua fixada depois da v2 do modelo;
  - tipo de resposta errado → 422;
  - foto não verificada ou conta de luz como foto → 422;
  - conferência "não feita" não conclui;
  - autor e data na resposta; limpar resposta;
  - versão velha → 409;
  - concluído não muda;
  - vistoria com checklist aberto → 409, e realizada depois de concluir;
  - checklist em vistoria realizada → 409;
  - cancelar a vistoria cancela o checklist.
  - **Banco, como `app_runtime`:** reabrir, alterar ou apagar resposta de concluído, foto não verificada, conta de luz
    como foto, vistoria realizada com checklist aberto, concluir sem obrigatórios, aplicar modelo arquivado e apagar
    checklist (sem permissão).
- Sete mutações detectadas:
  - na API: foto não verificada aceita, vistoria sem exigir checklist, concluir sem obrigatórios;
  - no banco: as mesmas três (as primeiras versões do teste não pegavam; os testes diretos no banco foram
    acrescentados por isso);
  - engenharia sem vínculo (escopo alargado na permissão).
- E2E (teste da engenharia):
  - a proprietária publica o modelo;
  - a engenharia aplica o checklist ligado à vistoria;
  - concluir sem resposta mostra a mensagem;
  - responde a conferência e escolhe a foto verificada;
  - a vistoria é barrada enquanto o checklist está aberto;
  - conclui e registra a vistoria;
  - axe no checklist aberto.
- E2E completo: 59 + 20 = 79 aprovados. Uma rodada anterior teve 3 falhas no WebKit por carga da máquina (11 min contra
  5 min); os três passaram sozinhos e a rodada repetida passou inteira.
- Contrato 0.14.0.
