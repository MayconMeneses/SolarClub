# ADR 0024 — Release 3 provisório, fatia 6b: equipamentos com número de série

- **Data:** 2026-12-01
- **Status:** Aceita como **provisória** (segue o ADR 0023)

## Contexto
Especificação: `SerializedAsset` (§10.3); "Registro mobile/PWA online-first, checklist, fotos, observações e seriais"
(Release 3). A invariante 4 diz: "Um equipamento pode ser substituído sem apagar o serial anterior; troca gera evento
de ativo".

## Decisão
- **Tabelas (migration 00027):**
  - `serialized_assets`:
    - tipo, fabricante, modelo e serial;
    - projeto, e a instalação opcional (do projeto e não cancelada);
    - estado: instalado → substituído | anulado, os dois definitivos.
  - `asset_events`: só inclusão. A aplicação não tem UPDATE nem DELETE nessa tabela.
- **O serial não muda.** Tipo, fabricante, modelo, projeto e instalação também não; o banco confere por gatilho.
  - Erro de digitação se resolve **anulando** com motivo; o registro fica guardado.
  - Troca real se resolve **substituindo**.
- **Substituir:**
  - o atual vira "substituído", com o motivo;
  - o novo, do mesmo tipo e no mesmo projeto, é registrado com `replaces_asset_id`;
  - cada equipamento é substituído no máximo uma vez;
  - eventos: `replaced` no antigo e `replacement` no novo, ligados entre si.
- **Serial único enquanto instalado:** o mesmo serial do mesmo tipo e fabricante, sem diferenciar maiúsculas e sem
  espaços nas pontas, não fica instalado duas vezes na empresa (409 `serial_in_use`).
  - A resposta não diz onde ele está.
  - Depois de substituído ou anulado, o serial fica livre.
  - Outra empresa pode ter o mesmo serial.
- **H41 — Quem escreve:** `project.asset.write`.
  - Proprietário e administrador: empresa.
  - Coordenador de instalação, técnico interno e pós-venda: só projetos vinculados.
  - A leitura segue `project.record.read`.
- **Fora desta fatia:**
  - foto do equipamento ou da etiqueta (depende do armazenamento em produção);
  - garantia ligada ao ativo (Release 4);
  - leitura de código de barras.

## Evidência
- `TestSerializedAssets` cobre:
  - **Acesso:** técnico sem vínculo → 404; vendedor → 403.
  - **Registro:**
    - tipo inválido, serial vazio, instalação inexistente;
    - registra com instalação e evento `registered`;
    - serial já instalado (maiúsculas e minúsculas) → 409;
    - o mesmo serial em outro tipo e em outra empresa é aceito.
  - **Substituição:**
    - sem motivo → 422; versão velha → 409;
    - substitui, com os dois ligados e os eventos;
    - o vendedor lê o histórico;
    - substituir já substituído → 409;
    - o serial antigo fica livre depois da troca.
  - **Anulação:** sem motivo → 422; anula; anular de novo → 409.
  - **Auditoria:** cinco operações.
  - **Banco, como `app_runtime`:**
    - trocar serial, reabrir substituído e substituto de outro tipo → 23514;
    - serial duplicado instalado → 23505;
    - alterar ou apagar histórico e apagar equipamento → sem permissão.
- **Oito mutações detectadas:**
  - substituído aceito (API e banco);
  - trocar serial no banco;
  - índice de serial desligado;
  - evento da troca no equipamento errado;
  - histórico alterável;
  - técnico sem vínculo;
  - substituto de outro tipo no banco.
- **E2E (teste da instalação):**
  - a proprietária registra um inversor e o substitui com motivo;
  - o novo aparece "no lugar de" o antigo;
  - o histórico mostra o motivo;
  - axe na tela de equipamentos.
- Suíte Go completa e Vitest (59) aprovados; E2E completo: 62 + 21 = 83 aprovados.
- Contrato 0.16.0.
