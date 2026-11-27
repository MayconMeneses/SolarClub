# ADR 0006 — Contrato OpenAPI 3.1.1, geração de tipos e verificação de conformidade

- **Data:** 2026-11-26
- **Status:** Aceita (decisão de bootstrap prevista na Especificação Técnica §8.1 e §15)

## Contexto
A API é contract-first (ADR-014). A especificação recomenda OAS 3.1.1, oapi-codegen para Go e geração
verificada em CI. Era preciso confirmar se o gerador suporta 3.1 numa versão já estável.

## Verificação feita (2026-11-26)
- README da tag **v2.8.2** do oapi-codegen (publicada em 31/10/2026): "Yes. Initial OpenAPI 3.1 support landed with #2336".
- kin-openapi v0.153.0 (07/11/2026) carrega/valida 3.1 e valida respostas com JSON Schema 2020-12.
- oapi-codegen v2.9.0 tem só 5 dias; não adotado (prudência de cadeia de suprimentos).

## Decisão
1. Contrato único em `contracts/openapi/v1/openapi.yaml` (OAS 3.1.1). Arquivo único até haver necessidade
   real de dividir em `/paths` e `/components` (exigiria bundling).
2. `oapi-codegen v2.8.2` fixado como `tool` no go.mod, gerando **só os tipos** (`internal/httpapi/apitypes`).
   Runtime `github.com/oapi-codegen/runtime v1.9.0` (16 dias) é usado só pelo alias de UUID.
3. Handlers escritos à mão sobre Chi (não o `ServerInterface` gerado), para manter adapters explícitos entre
   transporte e casos de uso. A conformidade é garantida por testes, não pela geração:
   - `TestContractIsValidOpenAPI`: o arquivo é OAS 3.1.1 válido;
   - `TestRoutesMatchContract`: paridade método+caminho nos dois sentidos (`chi.Walk` × operações);
   - todo teste HTTP passa por um transporte que valida a resposta real contra o contrato
     (`openapi3filter.ValidateResponse`), inclusive erros `application/problem+json`. Teste de mutação
     (campo obrigatório inexistente no contrato) confirmou que a validação acusa.
4. Erros: Problem Details (RFC 9457) com `type` = `/problems/<código>` e `request_id`.
5. Fora do contrato por decisão: redefinição de senha e convite (dependem de provedor de e-mail, adiado) e
   cadastro de empresa (feito por `cmd/bootstrap`, sem HTTP).

## Consequências
- Mudança de rota exige mudança no contrato no mesmo commit, ou o teste de paridade falha.
- CI regenera os tipos e falha se houver diferença.
- Frontend (Fase 3) gera tipos TypeScript do mesmo arquivo.
