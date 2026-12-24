# Runbook — backup, restore e exercício de restore

Decisão no ADR 0029. Vale hoje para o ambiente **local** (banco do `dev-db.ps1`, armazenamento `local`). Produção
ainda não existe; a seção 6 lista o que falta. Só dados sintéticos; nenhuma chave ou frase-senha entra no repositório.

## 1. O que entra no backup
| Arquivo | Conteúdo | Cifra |
|---|---|---|
| `db.dump.gpg` | `pg_dump -Fc` do banco inteiro: todas as empresas, schemas `public` e `river`, RLS, políticas, gatilhos e GRANTs | AES-256, frase-senha de dados |
| `storage.tar.gpg` | pasta dos arquivos dos documentos | AES-256, frase-senha de dados |
| `keys.env.gpg` | chaves da aplicação (`CSRF_SECRET`, `STORAGE_SIGNING_KEY`, senha da demonstração) | AES-256, **outra** frase-senha |
| `manifest.json` | data, banco, versão do goose e do pg_dump, quantidade de arquivos, tamanho e SHA-256 de cada `.gpg` | não tem dado pessoal |

- Frases-senha: uma para os dados e outra para as chaves, criadas no primeiro backup, fora do repositório. Guarde
  as duas **fora deste computador**, separadas dos backups e uma da outra. Sem elas não há restore.
- Cada backup vai para uma pasta própria, com a data UTC, fora do OneDrive e do repositório. O `backup.ps1` mostra o
  caminho no fim; `-OutRoot` troca o destino. O script recusa pasta de destino no OneDrive ou no repositório.
- O texto claro (dump, tar, chaves) só existe numa pasta de trabalho apagada no fim, com sucesso ou erro.

## 2. Fazer o backup
```powershell
.\scripts\demo.ps1 stop
.\scripts\backup.ps1
```
Pare a aplicação antes: o banco é copiado primeiro e os arquivos depois. Com tudo parado, a cópia é coerente.
O dump roda como superusuário do cluster local: com a RLS forçada, um dump feito por `solar_owner` ou `solar_app`
sai **vazio** sem dar erro.

## 3. Restaurar (sempre num banco novo)
```powershell
.\scripts\restore.ps1 -Backup "<pasta mostrada pelo backup.ps1>" -TargetDb solar_restore_x -StorageDir "<pasta nova>" -KeysOut "<arquivo novo>"
```
- O nome do banco precisa começar com `solar_restore_`, o banco não pode existir, a pasta precisa estar vazia e o
  arquivo de chaves não pode existir. O restore **nunca** sobrescreve.
- Antes de decifrar, o script confere o SHA-256 de cada `.gpg` contra o manifest. Mesmo sem o manifest, o gpg recusa
  arquivo adulterado.
- `-KeysOut` é opcional e usa a segunda frase-senha.
- **Cluster novo** (outra máquina): os papéis `solar_owner`, `app_runtime` e `solar_app` são do cluster, não do dump.
  A ordem é: `dev-db.ps1 init`, que cria os papéis, depois `restore.ps1`. Para trocar o banco de trabalho pelo
  restaurado, aponte as URLs de `dev.env` para o banco novo. O restore não renomeia nem apaga o banco antigo.

## 4. Conferir (antes de usar o banco restaurado)
```powershell
.\scripts\restore-check.ps1 -TargetDb solar_restore_x -TargetStorage "<pasta nova>"
```
**O verificador é ferramenta do exercício.** Ele compara com a origem viva, então só vale se a origem não mudou desde o
`backup.ps1`. Para isso, a aplicação fica parada do passo 2 ao 4 do exercício.

Num desastre de verdade a origem não existe mais. Nesse caso dá para conferir:
- o SHA-256 de cada `.gpg` contra o manifest, que o `restore.ps1` já faz;
- a quantidade de arquivos (`storage_files`) e a versão das migrations (`goose_version`) do manifest;
- a aplicação restaurada com o `restore-drill-client.mjs check`, se houver um arquivo de estado, ou à mão: entrar,
  abrir registros e baixar documentos;
- os testes de isolamento (passo 7 do exercício).

Rode o verificador **antes** de ligar a aplicação no banco restaurado. Qualquer escrita depois do restore, inclusive a
dos testes, muda as contagens e o gate `tabelas` reprova. Gates, com código de saída 0 só com todos PASS:
- **tabelas**: mesmas tabelas, contagem e hash do conteúdo;
- **centrais**: tabelas centrais com linhas;
- **migrations**: mesma versão do goose;
- **rls**: mesmas flags de RLS por tabela;
- **politicas**, **gatilhos**, **grants**: iguais aos da origem;
- **arquivos**: cada documento com arquivo na origem tem o arquivo restaurado com o SHA-256 gravado no banco;
- **pasta**: todos os arquivos da origem estão no destino, iguais.

Documento sem arquivo já na origem aparece como `INFO`: é um problema anterior ao backup, não do restore.

## 5. Exercício de restore (repetir a cada mudança de schema relevante e antes de cada release)
1. Com a demonstração ligada (`demo.ps1 start`), prepare os dados de prova:
   `node scripts/restore-drill-client.mjs prepare --api http://127.0.0.1:8080 --origin http://localhost:4180 --email proprietaria@demo.test --state <arquivo fora do repo>`.
   - A senha vem da variável `DRILL_PASSWORD`, com o valor do `SEED_PASSWORD` da demonstração.
   - O passo cria um cliente e uma oportunidade sintéticos, envia 3 PDFs, espera a verificação e prova o download.
   - Também deixa um envio aberto, com link de 10 minutos. Daqui até o passo 5 o tempo conta.
2. `demo.ps1 stop` e `backup.ps1`.
3. `restore.ps1` num banco `solar_restore_a`, com `-KeysOut`.
4. `restore-check.ps1`, que precisa dar PASS.
5. Suba a API (`apps/api/bin/demo-api.exe`) noutra porta, ligada ao banco e à pasta restaurados e com as chaves
   restauradas. Depois rode `node scripts/restore-drill-client.mjs check --api ... --origin ... --state ... --keys original`.
   O passo confere:
   - a sessão de antes do backup;
   - o CSRF antigo;
   - o link de envio antigo;
   - uma escrita nova;
   - o download de cada documento com o mesmo SHA-256.
6. Caso de chaves perdidas: restaure de novo num `solar_restore_b` e suba a API com chaves **novas** aleatórias.
   Rode o `check` com `--keys lost`.
7. Isolamento no banco restaurado: `go test ./internal/platform/database/`, com `TEST_DATABASE_OWNER_URL` e
   `TEST_DATABASE_APP_URL` apontando para o banco restaurado.
8. Negativos. Cada um precisa **reprovar**:
   - byte trocado num `.gpg`;
   - frase-senha errada;
   - frase de dados usada nas chaves;
   - anexo apagado;
   - RLS desligada numa tabela;
   - banco vazio;
   - restore por cima de `solar_dev` ou de um banco existente.
9. Limpeza: `DROP DATABASE` dos `solar_restore_*` e remoção das pastas restauradas e do arquivo de estado, que tem o
   cookie da sessão.
   - O `prepare` deixa em `solar_dev`: o cliente "Exercício de restore (fictício)", a oportunidade, os documentos
     sintéticos e uma sessão da proprietária, que vale até expirar.
   - São dados fictícios. A sessão perde o uso quando o arquivo de estado é apagado.

## 6. Produção (ainda não existe: BLOCKED)
Falta decidir e testar:
- **Banco**:
  - backup do provedor gerenciado, com recuperação até um ponto no tempo, ou `pg_dump` agendado;
  - papel próprio de backup (`BYPASSRLS` e `pg_read_all_data`), nunca o da aplicação;
  - retenção, cópia fora da conta principal, RPO e RTO.
- **Arquivos no R2**: estratégia de cópia do bucket (ADR 0025), definida quando a conta existir.
- **Chaves**: ficam no gerenciador de segredos da hospedagem. Perder `CSRF_SECRET` ou `STORAGE_SIGNING_KEY` só
  derruba os tokens e links em uso (ADR 0029). Perder as chaves do R2 exige criar outras na Cloudflare.
- Repetir este exercício no ambiente de produção, ou numa cópia dele, antes do primeiro cliente (bloqueador da
  §13.4).
