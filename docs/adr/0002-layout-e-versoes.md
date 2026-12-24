# ADR 0002 — Layout do repositório e versões fixadas no bootstrap

- **Data:** 2026-11-26
- **Status:** Aceita (decisão de implementação dentro da arquitetura aprovada)

## Contexto
O prompt mestre traz uma árvore "de referência" (`cmd/`, `internal/`, `web/`). A Especificação Técnica §3.2
traz outra (`apps/api`, `apps/web`, `contracts/openapi/v1`, `docs/adr`). Pela hierarquia documental, a
Especificação prevalece sobre recomendações complementares.

## Decisão
1. Seguir a árvore da Especificação Técnica §3.2: `apps/api` (módulo Go), `apps/web` (Vue, Fase 3),
   `contracts/openapi/v1`, `docs/{adr,architecture,runbooks}`, `scripts/`.
2. Código gerado pelo SQLC em `apps/api/db/generated/dbgen` (pacote `dbgen`), nunca editado à mão.
3. Versões, conferidas em 2026-11-26 no proxy oficial do Go (`go list -m <mod>@latest`), em go.dev/dl e em
   postgresql.org/versions.json:

| Componente | Versão | Observação |
|---|---|---|
| Go | toolchain go1.27.5 (`go 1.27` no go.mod) | último patch estável da linha 1.27 |
| pgx | v5.13.0 | publicado em 11/11/2026 |
| Goose | v3.30.1 | v3.30.2 saiu em 25/11/2026; aguardar 2 semanas antes de subir (prudência de cadeia de suprimentos) |
| sqlc | v1.31.1 | fixado como `tool` no go.mod (`go tool sqlc`) |
| google/uuid | v1.6.0 | IDs UUIDv7 gerados no backend |
| PostgreSQL (dev) | 18.7 | binários oficiais EDB; 19.0 ainda é .0. Produção continua adiada (ADR-004) |
| River | v0.51.2 (a adotar na Fase 2) | migrations pelo migrator do próprio River, fora do Goose |

4. O arquivo zip do PostgreSQL usado em dev tinha SHA-256 `ead0bbc27fb678fa24dcf86b738981323042abd073c744103bf7f3aed23f9a33`.
   A EDB não publica checksum na página de download; não foi possível conferir contra fonte oficial.

## Consequências
- Atualizações de versão passam por PR com leitura de changelog e testes completos.
- A pasta do cluster local fica fora do OneDrive e do repositório (sincronização de arquivos de um cluster ativo
  pode corromper dados). O cabeçalho de `scripts/dev-db.ps1` diz qual é.
