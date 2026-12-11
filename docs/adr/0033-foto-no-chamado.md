# ADR 0033 — Foto no chamado do portal

Situação: provisório, feito em 2026-12-10 (item "para depois" do ADR 0032). Migration 00033.

## Contexto
O cliente só podia descrever o problema em texto. Uma foto do inversor ou do erro evita visita. O sistema já tem um
caminho seguro para receber arquivo (ADR 0013), mas os documentos são da venda e os papéis que os veem são outros.

## Decisão
- **É um documento, com tipo próprio** (`ticket_photo`) preso ao chamado (`documents.ticket_id`): reaproveita link de
  uso único, checksum, quarentena e verificação no worker, sem segundo caminho de envio.
- **Fora do comercial**: não entra nas listas de documentos, no histórico da venda nem na publicação, e não abre pelas
  rotas de documento. Só se chega à foto pelo chamado.
- **Quem vê**: o próprio cliente e quem tem `ticket.record.read` no projeto. Nenhuma permissão nova.
- **Quem envia**: só a conta de portal do dono do chamado, com `customer.portal.ticket`, enquanto ele está ativo.
- **Limites**: JPEG ou PNG, 10 MB, 5 por chamado (recusada e abandonada não contam), dentro do limite de envios por conta.
- **Links revalidados no uso**: conta revogada depois do pedido não envia nem baixa. Cada propósito tem a própria marca.
- **Segunda barreira no banco**: gatilho e CHECKs recusam foto de quem não é o cliente, chamado alheio ou encerrado, PDF,
  troca de chamado e documento comum criado por conta de portal.

## Consequências
- A foto pode ser vista na própria tela (botão Ver, desde 2026-12-10), pelo mesmo link curto e revalidado do download;
  nada fica guardado no navegador e a CSP não mudou. Só é pedida ao clicar, e cada vista entra na auditoria.
- (Resolvido no ADR 0034 para a foto do chamado.) A foto pode trazer localização nos metadados (EXIF); o servidor não remove, igual às fotos da vistoria. Decidir junto
  com a política de privacidade.
- Antivírus real continua pendente (ADR 0013): antes de dados reais, o gate segue BLOCKED.
