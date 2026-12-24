# Banco local e testes de isolamento

Somente dados sintéticos. Nada aqui serve para produção.

## 1. Criar o banco local (uma vez)
1. Baixe os binários oficiais do PostgreSQL 18.x para Windows (zip "binaries" da EDB) e extraia na
   pasta indicada no cabeçalho de `scripts/dev-db.ps1` (precisa existir `pgsql\bin\initdb.exe`). Fica fora do OneDrive de propósito.
2. Rode:

```powershell
.\scripts\dev-db.ps1 init
```

Isso cria o cluster em `127.0.0.1:55432`, os papéis `solar_owner`, `app_runtime`, `solar_app` (ADR 0003),
os bancos `solar_dev` e `solar_test`, e grava as URLs com senhas aleatórias em `dev.env`, fora do
repositório (`dev-db.ps1 env` mostra o caminho).
O E2E (`npm run e2e`) não usa nenhum dos dois: o runner apaga e recria o banco `solar_e2e` (mesmos papéis) a cada
execução, com o superusuário de `dev.env`. Nada do E2E cai na demonstração (`solar_dev`).

Depois de reiniciar o computador:

```powershell
.\scripts\dev-db.ps1 start
```

## 2. Rodar os testes de banco
```powershell
.\scripts\test-db.ps1
```

O script carrega `dev.env`, define `REQUIRE_DB=1` e roda `go test -race -count=1 ./...` em `apps/api`.
Com `REQUIRE_DB=1`, banco ausente é **falha**, não skip. Sem essa variável, os testes de banco aparecem como
SKIP (NOT_RUN), o que não é aprovação.

O `TestMain` (pacote `internal/platform/testdb`) apaga os schemas `river` e `public` do banco `solar_test`, aplica as
migrations, desce até a versão 0 e sobe de novo (prova de reversibilidade em banco limpo) e, por último, roda o
migrator do River. Pacotes de teste que usam o banco rodam em série por um advisory lock (não recriam o schema
ao mesmo tempo).

## 3. Migrations em dev
```powershell
.\scripts\dev-db.ps1 env   # mostra onde está o dev.env
```
Com `DATABASE_OWNER_URL` definida: `go run ./cmd/migrate up|down|status` dentro de `apps/api`.

## 4. Regenerar o código SQLC
```powershell
cd apps/api; go tool sqlc generate; go tool sqlc vet
```
CI deve falhar se `sqlc generate` produzir diff.
