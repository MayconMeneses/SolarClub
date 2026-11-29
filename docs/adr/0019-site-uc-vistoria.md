# ADR 0019 — Release 2 provisório, fatia 4a: site/unidade consumidora, vistoria e documentos para a engenharia

- **Data:** 2026-11-29
- **Status:** Aceita como **provisória** (segue o ADR 0016; substituível pelo Pacote MVP)

## Contexto
O Release 2 da Especificação Técnica pede "Site/Unidade Consumidora, vistoria, dados técnicos contextuais". A §10
põe Site/ConsumerUnit no grupo CRM (cadastro do cliente, "dados progressivos e minimizados") e o projeto apontando
para cliente/site. A invariante 10 diz que informação não informada não vira zero nem é inferida. O ADR 0016 deixou
para esta fatia os documentos do projeto para a engenharia.

## Divisão
- **4a (esta entrega):** site/UC do projeto, vistoria e leitura/download de documentos técnicos pela engenharia.
- **4b (próxima):** a engenharia envia fotos da vistoria (hoje só o comercial envia documentos, pela oportunidade).

## Decisão
- **`customer_sites`** (migration 00021): pertence ao cliente.
  - Só o nome do local é obrigatório. Endereço, distribuidora, número da UC, classe, ligação e consumo médio são
    opcionais: null significa "não informado", e consumo zero é recusado.
- **`project_sites`:** um site por projeto, numa tabela de vínculo, porque o projeto é imutável pela aplicação.
  - Um gatilho garante que o site é do mesmo cliente do projeto.
  - `PUT /projects/{id}/site` com estado completo e versão. `version: null` cria; criar de novo → 409 `site_exists`.
  - Telas de site no cadastro do cliente ficam para depois.
- **`site_surveys`:** vistoria com estado agendada → realizada | cancelada, sendo as duas finais (409
  `survey_closed`, e o gatilho recusa qualquer mudança).
  - Realizada exige data (não futura no fuso da empresa), tipo de telhado e o que foi encontrado. Cancelada exige
    motivo.
  - Área útil e sombreamento são opcionais.
  - Fotos **não** são exigidas nesta fase: a engenharia ainda não envia arquivos (4b).
- **H32 — Permissões:** `project.site.write` e `project.survey.write` para proprietário, administrador e gestor
  comercial (empresa) e para a engenharia (projeto). A leitura segue `project.record.read`, então o vendedor da
  venda lê.
  - O técnico interno não recebe: a Especificação descreve o papel com "checklists e envio de evidências", não com
    vistoria.
  - Quem agenda pode atribuir a vistoria a outra pessoa só com escopo de empresa.
- **H33 — Documentos para a engenharia:** a engenharia passa a ver e baixar, no projeto, só os documentos dos tipos
  `site_photo` e `energy_bill`, com `document.file.download` no escopo de projeto.
  - O contrato traz valores e fica fora, como no H25.
  - O filtro de vínculo e de tipo está na consulta (`DocGet` e `DocList`), e não na tela. Vale para a lista, para o
    pedido de link e para o download em si.
  - Desvincular invalida até o link já emitido.
  - A conta de luz costuma ter nome, endereço e às vezes CPF: a engenharia passa a ver esse dado pessoal, que é
    necessário para o dimensionamento.
  - A engenharia continua sem acesso à oportunidade (comercial).
- **Dados pessoais:** o endereço da instalação e o número da UC (ligado ao titular) entram no inventário de dados.

## Evidência
- `TestEngineeringSeesOnlyTechnicalDocuments` cobre:
  - sem vínculo, 404 na lista e no download;
  - vinculada, vê 2 de 3 documentos (sem o contrato);
  - download do contrato dá 404, e o da foto dá 200;
  - a oportunidade continua 403;
  - o vendedor vê os 3;
  - desvincular invalida o link já emitido.
- Mutação: tirar o filtro de tipo faz o teste falhar.
- `TestProjectSiteAndSurvey` cobre:
  - o site nasce só com o nome e o resto fica null;
  - consumo zero recusado;
  - `site_exists` e conflito de versão;
  - o vendedor lê, mas não escreve;
  - a engenharia não atribui a vistoria a outra pessoa;
  - realizada exige data, telhado e resultado, e não aceita data futura; cancelada exige motivo;
  - vistoria final → 409;
  - como `app_runtime`: vistoria realizada sem resultado, mudança em vistoria final, `DELETE` e site de outro cliente
    no projeto, todos recusados.
- E2E: a engenharia cadastra o local, agenda e registra a vistoria e vê a área de documentos (axe sem violações).
- Contrato 0.11.0.
