# ADR 0013 — Documentos com o fluxo §9.3 atrás de interfaces (armazenamento local em desenvolvimento)

- **Data:** 2026-11-27
- **Status:** Aceita como **provisória** (continuação dos ADRs 0011 e 0012)

## Contexto
O Release 1 exige documentos ("venda aprovada vira projeto mantendo versão, itens, documentos e valores"). A
Especificação Técnica §9.3 define o fluxo: intenção de envio → URL pré-assinada de curta duração → envio direto ao
bucket privado → conclusão com checksum → quarentena → antivírus no worker → disponível só depois de verificado. O
provedor de armazenamento compatível com S3 e o de antivírus dependem da escolha de hospedagem, ainda não feita.

## Decisão
- **Fluxo completo atrás de duas interfaces** (`internal/platform/storage`): `Store` (gravar, abrir, apagar) e
  `Scanner`. Links assinados com HMAC-SHA256 (`STORAGE_SIGNING_KEY`) fazem o papel da URL pré-assinada.
- **Driver `local`**: a própria API faz o papel do bucket (`PUT /api/v1/storage/uploads/{token}` e
  `GET /api/v1/storage/downloads/{token}`), gravando numa pasta fora do OneDrive (`STORAGE_LOCAL_DIR`). Essas rotas
  ficam fora do limite de corpo e do prazo das rotas comuns; o limite é o tamanho declarado.
- **Varredura `dev`**: não é antivírus; só recusa a assinatura de teste EICAR, para exercitar o caminho de recusa.
- **Fail closed**: com `APP_ENV=production`, a configuração recusa `STORAGE_DRIVER=local` e `DOCUMENT_SCANNER=dev`.
  Sem driver configurado, as rotas de documento respondem 503.
- **Regras do arquivo**: só PDF, JPEG e PNG (SVG/HTML seriam XSS na mesma origem); tipo real conferido por magic
  bytes; tamanho igual ao declarado; SHA-256 calculado no servidor e comparado com o do cliente; chave
  `<empresa>/<documento>` gerada pelo servidor (CHECK no banco); nome enviado é só exibição, saneado; download como
  anexo, `no-store`, `nosniff` e com o tipo da lista, nunca adivinhado.
- **Links são credenciais**: uso único para envio (estado `pending`), 10 min; download, 1 min; nunca em log (o log
  de acesso grava só o padrão da rota; testado). A permissão de quem pediu o link é conferida de novo no uso.
- **Estados** `pending → uploaded → quarantined → verified | rejected` (e `pending → expired`), garantidos por
  gatilho; verificação como job do River inserido na mesma transação da conclusão.

## Hipóteses (rever com o Pacote MVP)
- **H19 — Permissões**: `document.file.read` e `document.file.upload` novos; Vendedor com escopo `self` pela
  oportunidade; `document.file.download` passa a valer também para gestor comercial e vendedor (self). Engenharia
  só com escopo de projeto (negado até existir vínculo).
- **H20 — Documento do projeto é referência**: o projeto mostra os documentos da oportunidade de origem, sem
  cópia. Tipos nesta fase: conta de luz, foto do local, contrato, outro.
- **H21 — Limite** de 20 MB por arquivo (`DOCUMENT_MAX_BYTES`).

## Pendências (BLOCKED na escolha do provedor)
- ~~Driver S3 real~~ — feito em 2026-12-02 (ADR 0025, Cloudflare R2). O navegador não fala com o bucket (os links
  continuam passando pela API), então a CSP não muda.
- Antivírus real no worker.
- ~~Limpeza física~~ — feita em 2026-11-28 (migration 00017): job periódico do worker (a cada hora) chama
  `documents_expire_stale`, que percorre as empresas ativando o contexto de cada uma (o RLS continua valendo);
  intenção vencida há mais de 1 hora vira `expired`, envio não concluído há mais de 1 dia vira `rejected`
  (`not_completed`) com o arquivo apagado e o registro no histórico. Cortes mais curtos são recusados pelo banco.
- Retenção e exclusão de documentos (a conta de luz tem nome, endereço e às vezes CPF): decisão do proprietário.
