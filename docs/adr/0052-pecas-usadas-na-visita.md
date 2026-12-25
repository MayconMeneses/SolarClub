# ADR 0052 — Peças usadas na visita de pós-venda

- **Data:** 2026-12-24
- **Status:** Aceita como **provisória** (completa o ADR 0027)

## Contexto
A ordem de serviço só tinha o resultado em texto. O que foi trocado ou gasto na visita ficava misturado na frase, sem
quantidade, e não dava para conferir depois.

## Decisão
- **Tabela `work_order_parts` (migration 00040):** peça, quantidade (até 3 casas, como na proposta), unidade e quem
  registrou.
- **Só com a ordem em execução** e o chamado ativo (409 `work_order_not_in_progress`). Concluída ou cancelada, a lista não
  muda mais. A regra está na API e em gatilho no banco.
- **Corrigir é tirar e registrar de novo.** Tirar não apaga: a linha guarda quem tirou e quando, e o histórico do chamado
  mostra as duas ações. A aplicação não tem permissão no banco para apagar nem para mudar a quantidade.
- **Permissão:** `ticket.record.write`, a mesma de concluir a ordem. O técnico registra nos projetos a que está vinculado.
- **A versão da ordem não muda** com as peças: quem está com o formulário de conclusão aberto não recebe conflito.
- **O cliente não vê:** o portal não mostra nem avisa sobre peças.
- **Exportação:** `ordem_pecas.csv`, incluindo as retiradas.
- Contrato 0.34.0: `parts` em cada ordem e as rotas `POST .../work-orders/{id}/parts` e `DELETE .../parts/{partId}`.

## Limites
- Sem preço, custo ou estoque: a peça é texto livre, sem catálogo.
- Trocar um equipamento com número de série continua no cadastro de equipamentos (ADR 0024); a peça não o altera.

## Evidência
Ver `docs/CHANGELOG.md`, 2026-12-24.
