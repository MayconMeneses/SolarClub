# Runbook — ligar o armazenamento de documentos no Cloudflare R2

Decisão no ADR 0025. Nada aqui usa dado real, e nenhuma chave entra no repositório.

## 1. No painel da Cloudflare (feito pelo dono)
1. Em **R2 Object Storage**, crie um bucket, por exemplo `solar-documentos-prod`.
   - Localização: **automática**, ou a jurisdição que a política de privacidade definir.
   - **Não** ative acesso público nem domínio público: o bucket é privado, e a API é a única que fala com ele.
2. Em **R2 > Manage API tokens**, crie um token com:
   - permissão **Object Read & Write**;
   - escopo **só no bucket criado**;
   - sem prazo, ou com o prazo da política de rotação de chaves.
3. Anote os três valores que a Cloudflare mostra **uma única vez**: Access Key ID, Secret Access Key e o endpoint
   `https://<id-da-conta>.r2.cloudflarestorage.com`.
   Guarde os três no gerenciador de segredos da hospedagem. **Nunca** em arquivo do repositório.

## 2. Variáveis da API e do worker
```
STORAGE_DRIVER=s3
S3_ENDPOINT=https://<id-da-conta>.r2.cloudflarestorage.com
S3_BUCKET=solar-documentos-prod
S3_ACCESS_KEY_ID=<do token>
S3_SECRET_ACCESS_KEY=<do token>
S3_REGION=auto
STORAGE_SIGNING_KEY=<base64 de 32 bytes aleatórios, próprio de produção>
DOCUMENT_SCANNER=<provedor de antivírus — ainda não escolhido>
```

- Ao iniciar, a API e o worker conferem o bucket. Se a chave ou o bucket estiverem errados, eles **não sobem**, e
  a mensagem diz o motivo.
- Em produção, `DOCUMENT_SCANNER=dev` é recusado. Enquanto o antivírus não for escolhido, documentos em produção
  ficam desligados (`STORAGE_DRIVER=none`).

## 3. Conferir depois de ligar
- A API sobe sem erro de armazenamento.
- Envie um documento de teste (dado sintético), espere ficar "Disponível" e baixe.
- No painel do R2, o objeto aparece com a chave `<empresa>/<documento>` e sem acesso público.
- Apague o documento de teste.
