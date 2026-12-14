# ADR 0035 — O cliente escolhe o equipamento no chamado

Situação: provisório, feito em 2026-12-10 (item "para depois" do ADR 0032). Sem migration.

## Decisão
- Ao abrir o chamado no portal, o cliente pode apontar o equipamento com problema. É **opcional**: quem não sabe deixa
  "Não sei ou não se aplica".
- Aparecem só os **instalados nos projetos dele**, com tipo, fabricante e número de série, que estão na etiqueta do
  equipamento dele. Modelo, histórico de trocas e anulados não saem no portal.
- **Módulos ficam fora**: são dezenas iguais, e do chão não se lê o número de série. O cliente descreve no texto.
- O servidor aceita só o que a lista mostra; o resto recebe 422. O gatilho da 00028 segue como segunda barreira.
- Depois de aberto, o equipamento do chamado não muda (regra da 00028).
