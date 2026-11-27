# Rodar a API localmente (dados sintéticos)

Pré-requisito: banco local criado (`docs/runbooks/testes-banco.md`).

## Variáveis de ambiente
| Variável | Obrigatória | Exemplo / padrão |
|---|---|---|
| `DATABASE_URL` | sim | do `dev.env` (papel `solar_app`) |
| `PUBLIC_ORIGIN` | sim | `http://127.0.0.1:8080` em dev; em produção, a origem HTTPS real |
| `CSRF_SECRET` | sim | base64 de 32+ bytes aleatórios; gere um por ambiente, nunca versione |
| `HTTP_ADDR` | não | `127.0.0.1:8080` |
| `SESSION_IDLE` / `SESSION_ABSOLUTE` | não | `30m` / `12h` |
| `LOG_LEVEL` | não | `info` |
| `TLS_CERT_FILE` / `TLS_KEY_FILE` | não | certificado local, se quiser HTTPS em dev |
| `PASSWORD_HASH_CONCURRENCY` | não | `4` |

O cookie `__Host-session` é sempre `Secure`. Navegadores aceitam cookie Secure em `http://localhost`/`127.0.0.1`;
o `curl` não reenvia cookie Secure por http — use HTTPS local para testar sessão pelo terminal.

## Passos
```powershell
cd apps/api
```

```powershell
go run ./cmd/migrate up
```

Depois do `up`, as tabelas internas do River (schema `river`), com o migrator do próprio River:

```powershell
go run ./cmd/migrate river-up
```

Worker (jobs em segundo plano: limpeza periódica de sessões), num terminal separado:

```powershell
go run ./cmd/worker
```

Criar empresa sintética (a senha vem só da variável, nunca de argumento):

```powershell
$env:BOOTSTRAP_PASSWORD = "uma frase longa só para dev"; go run ./cmd/bootstrap -tenant "Solar Exemplo" -email owner@exemplo.test -name "Owner Exemplo"
```

```powershell
go run ./cmd/api
```

Verificar: `GET /health/live`, `GET /health/ready`. Contrato das rotas: `contracts/openapi/v1/openapi.yaml`.

## Regenerar código
```powershell
go generate ./internal/httpapi/apitypes; $env:CGO_ENABLED = "0"; go tool sqlc generate
```
