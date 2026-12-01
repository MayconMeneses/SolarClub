# ADR 0020 — Release 2 provisório, fatia 4b: a engenharia envia fotos da vistoria

- **Data:** 2026-12-01
- **Status:** Aceita como **provisória** (segue o ADR 0019)

## Contexto
Na fatia 4a a engenharia passou a ver e baixar foto do local e conta de luz dos projetos vinculados, mas só o
comercial enviava documentos, e só pela oportunidade. Os documentos pertencem à oportunidade de origem (ADR 0013,
H20).

## Decisão
- **Envio pelo projeto:** `POST /projects/{id}/documents/upload-intents` cria o documento na oportunidade de origem,
  com o mesmo fluxo da §9.3: link de uso único, checksum, quarentena e verificação no worker.
  - Empresa e vendedor (pela venda) enviam pelo projeto como enviariam pela oportunidade.
- **H34 — Escopo de projeto só envia foto do local, em imagem:** `document.file.upload` com escopo de projeto para a
  engenharia (migration 00022).
  - A engenharia vinculada só pede envio de `site_photo` em JPEG ou PNG (422 `not_allowed` para outro tipo ou
    formato).
  - O recebimento do arquivo e a conclusão usam o alcance por projeto, com o filtro de tipo na consulta: a
    engenharia não conclui envio de contrato nem de conta de luz, mesmo de projeto vinculado.
  - Desvincular invalida o link de envio já emitido.
- **Vistoria e foto:** a foto fica nos documentos do projeto, sem ligação direta com uma vistoria específica.
  "Realizada" continua não exigindo foto.
  - Ligar foto a vistoria, e exigir foto, fica para os checklists versionados (fatia 5), que tratam de evidência
    obrigatória.
- A engenharia continua sem acesso à oportunidade.

## Evidência
- `TestEngineeringUploadsSurveyPhoto` cobre:
  - sem vínculo, 404;
  - contrato e PDF recusados para a engenharia;
  - a foto é enviada, concluída e verificada, e aparece no projeto (vista pelo vendedor) na oportunidade de origem;
  - o vendedor envia contrato e conta de luz pelo projeto, e a engenharia não conclui nenhum dos dois (404);
  - o link de envio deixa de valer ao desvincular.
- Duas mutações detectadas: tirar o bloqueio de tipo no pedido, e alargar o alcance de envio da engenharia.
- E2E: a engenharia envia a foto pelo projeto e ela chega a "Disponível" depois da verificação.
- Contrato 0.12.0.
