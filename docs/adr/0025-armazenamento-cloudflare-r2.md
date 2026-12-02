# ADR 0025 — Armazenamento de documentos em produção: Cloudflare R2 (S3 compatível)

- **Data:** 2026-12-02
- **Status:** Aceita. O código está pronto e testado contra um servidor S3 local. **Não foi verificado contra o R2
  real**, porque a conta e as chaves são do dono.

## Contexto
O ADR 0013 deixou o driver S3 BLOCKED na escolha do provedor. Em 2026-12-02 o dono escolheu o **Cloudflare R2**: é
compatível com S3, não cobra saída de dados e tem cota gratuita inicial.

## Decisão
- **Driver `STORAGE_DRIVER=s3`** com `github.com/minio/minio-go/v7` (v7.0.95).
  - É uma biblioteca só de cliente S3, e só ela entra no binário (conferido com `go list -deps ./cmd/...`).
  - O mesmo driver serve para qualquer provedor compatível com S3.
- **O navegador nunca fala com o bucket.**
  - Envio e download continuam passando pelas rotas da API, com links HMAC de uso único do ADR 0013.
  - O bucket fica **privado**, sem URL pública nem pré-assinada do provedor.
  - Por isso a CSP não muda: o `connect-src` continua só com a própria origem.
- **Gravação:**
  - o arquivo vai primeiro para um temporário local (`STORAGE_TMP_DIR`, opcional), com SHA-256 e limite de tamanho
    no caminho;
  - só depois sobe ao bucket, com tamanho conhecido;
  - o bucket nunca recebe objeto maior que o declarado, e o hash é do que foi gravado.
  - **Uso único:** a chave existente dá `ErrExists`, conferido com `StatObject` antes de gravar. A chave é gerada
    pelo servidor (UUIDs), e o link de envio é de uso único. Por isso não foi usado o PUT condicional do provedor.
  - O tipo real do arquivo fica no banco; no bucket, o objeto é `application/octet-stream`.
- **Ao iniciar:** API e worker conferem o bucket e as credenciais (`Runtime.Check`). Se falhar, não sobem
  (fail closed).
- **Variáveis:**
  - `S3_ENDPOINT`: `https://<conta>.r2.cloudflarestorage.com`, sem caminho;
  - `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`;
  - `S3_REGION`: padrão `auto`, a região do R2.
  - Em produção, o endpoint precisa ser `https`.
- **Antivírus continua BLOCKED.** Em produção, `DOCUMENT_SCANNER` precisa de um provedor real: `dev` é recusado.
  Por isso documentos em produção **ainda não ligam** só com o R2.

## Evidência
- **Servidor S3 de teste:** `gofakes3` em memória. Fala o mesmo protocolo HTTP e usa a mesma assinatura (SigV4) que
  o R2; é dependência **só de teste**.
- `TestS3PutIsSingleUseLimitedAndHashed` cobre:
  - grava e confere tamanho e SHA-256;
  - segunda gravação na mesma chave → `ErrExists`;
  - maior que o declarado → `ErrTooLarge`, e nada chega ao bucket;
  - leitura igual ao gravado;
  - apagar duas vezes é seguro, e depois a leitura dá "não existe";
  - chaves inválidas recusadas.
- `TestS3CheckFailsWithoutBucket`: bucket inexistente falha ao iniciar, também por `Runtime.Check`; o driver local
  não tem o que conferir.
- `TestLoadRuntimeS3`:
  - configuração válida;
  - recusa sem endpoint, endpoint com caminho, sem bucket, sem chave, sem segredo, `http` em produção e antivírus
    `dev` em produção;
  - aceita `http` local em desenvolvimento.
- Três mutações detectadas: limite de tamanho, uso único, chave inválida.
- Suíte Go completa aprovada.

## Para ligar (passos do dono)
Ver `docs/runbooks/cloudflare-r2.md`. Em resumo:
1. Criar o bucket.
2. Criar um token de API com "Object Read & Write" só nesse bucket.
3. Configurar as variáveis.
4. Escolher o antivírus.
