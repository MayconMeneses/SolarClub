# ADR 0029 — Release 4: backup criptografado e exercício de restore (ambiente local)

- **Data:** 2026-12-04
- **Status:** Aceita para o ambiente local. Produção: **BLOCKED** (não existe ainda; chaves do R2 pendentes)

## Contexto
A especificação pede:
- §12: backups criptografados e segregados, com teste de restore de banco, anexos e chaves;
- §13.4, caso bloqueador: backup e restore reais, incluindo chaves, metadados e anexos;
- Release 4: exercício de restore.

Até aqui não havia script de backup. O banco tem RLS forçada: o dono das tabelas (`solar_owner`) e a aplicação
(`solar_app`) só veem linhas com `app.tenant_id` definido.

## Decisão
- **Três scripts** em `scripts/`, todos com funções comuns em `backup-common.ps1`:
  - `backup.ps1`: `pg_dump -Fc` do banco inteiro, depois tar da pasta de documentos, depois cópia das chaves;
  - `restore.ps1`: sempre num banco novo `solar_restore_*` e numa pasta vazia; nunca sobrescreve;
  - `restore-check.ps1`: compara origem e destino; o código de saída é o gate.
- **Usuário do dump: o superusuário do cluster local.** Um dump como `solar_owner` ou `solar_app` sai vazio sem erro,
  por causa da RLS forçada. O restore também roda como superusuário, porque o dono não grava em tabela com RLS
  forçada. Em produção vale o backup do provedor ou um papel próprio de backup (`BYPASSRLS` e `pg_read_all_data`),
  nunca o papel da aplicação.
- **Criptografia:**
  - gpg simétrico, AES-256, com chaveiro temporário para não tocar no da pessoa;
  - dados (banco e arquivos) e chaves com frases-senha **diferentes**;
  - as frases ficam em `%USERPROFILE%\.solar-dev`, fora do repositório, e o dono guarda cópia fora da máquina;
  - os backups ficam fora do OneDrive, e o texto claro só existe numa pasta de trabalho apagada no fim.
- **Integridade:** o manifest guarda o SHA-256 de cada `.gpg`, e o restore confere antes de decifrar. O gpg também
  recusa arquivo adulterado por conta própria.
- **Verificação completa, não só contagem:**
  - por tabela de `public` e `river`, a contagem e o MD5 do conteúdo ordenado;
  - versão do goose, flags de RLS, políticas, gatilhos, GRANTs de `app_runtime` e `solar_app`;
  - SHA-256 de cada anexo contra o valor gravado no banco.
- **O papel das chaves**, medido no exercício:
  - `CSRF_SECRET` e `STORAGE_SIGNING_KEY` só protegem tokens e links de vida curta;
  - a sessão usa hash sem chave e sobrevive à troca das duas;
  - perder essas chaves derruba só o que estava em uso (CSRF das abas abertas, links de envio e de download ainda
    abertos);
  - elas vão no backup mesmo assim, para o restore ser transparente.

## Evidência (exercício local de 2026-12-05 01:50 UTC)
**Ambiente e dados**
- Banco da demonstração `solar_dev`: 50 tabelas, migration 30, dados sintéticos.
- Pasta `demo-storage` com 6 arquivos.
- Volume: `db.dump.gpg` com 2,0 MB.

**Tempos**
- Backup: 5 s.
- Restore: 6 a 7 s.
- Restore mais verificação: 11 s.

**Restore com as chaves originais**
- `restore-check` PASS em todos os 9 gates, nos bancos `solar_restore_b` e `solar_restore_d`:
  - 50 tabelas com contagem e conteúdo iguais;
  - 45 conjuntos de flags de RLS, 55 políticas, 43 gatilhos e 152 GRANTs iguais;
  - 6 anexos conferidos pelo SHA-256.
- Aplicação ligada ao restaurado (`restore-drill-client check --keys original`): PASS.
  - A sessão de antes do backup vale (200).
  - O CSRF antigo é aceito (201).
  - O link de envio aberto antes do backup é aceito (204).
  - Uma escrita nova grava (envio 204, conclusão 200).
  - Os 3 documentos baixam com o mesmo SHA-256.

**Chaves perdidas** (`--keys lost`, com chaves novas aleatórias): PASS.
- A sessão vale.
- O CSRF antigo é recusado (403) e o link de envio antigo é recusado (403).
- Escrita nova e downloads funcionam com links novos.

**Mutação de cada gate**, cada uma num restore novo: só o gate correspondente reprova.
- Uma célula de `customers` alterada, com a mesma contagem: `tabelas`.
- `DROP POLICY asset_events_tenant`: `politicas`.
- `DISABLE TRIGGER audit_events_no_truncate`: `gatilhos`.
- `REVOKE INSERT ON asset_events FROM app_runtime`: `grants`.
- Depois das mutações, o restore limpo voltou a passar nos 9 gates.

**Isolamento** no banco restaurado: `go test ./internal/platform/database/` com 54 testes PASS.

**Negativos**, todos reprovados como esperado:
- byte trocado no `.gpg`: o restore recusa pelo manifest, e o gpg recusa sozinho;
- frase-senha errada;
- a frase de dados não abre as chaves;
- anexo apagado: gates `arquivos` e `pasta` em FAIL;
- RLS forçada desligada em `customers`: gate `rls` em FAIL;
- banco vazio: 9 gates em FAIL;
- restore sobre `solar_dev` ou sobre um banco existente: recusado.

**Erros meus durante o exercício, corrigidos**
- A primeira verificação rodou depois das escritas de teste e acusou diferença em 5 tabelas. A ordem certa, com a
  verificação antes de ligar a aplicação, está no runbook.
- O primeiro negativo de senha errada apontou para um arquivo inexistente. Foi refeito com o arquivo certo.

## Achado anterior ao backup
136 documentos de `solar_dev` em estado enviado, em quarentena ou verificado não têm arquivo. Causa: o E2E usa o banco
`solar_dev` com uma pasta de armazenamento temporária, apagada no fim de cada execução. Não afeta o restore (o
verificador relata isso à parte), mas mistura dados do E2E com os da demonstração. Separar o banco do E2E fica como
melhoria. **Feito em 2026-12-07** (ADR 0030, F5): o E2E usa `solar_e2e`. Os documentos sem arquivo que já estão em
`solar_dev` ficaram como estavam.

## Limite do verificador
O `restore-check` compara com a origem viva. Por isso, só vale no exercício, com a origem parada e sem mudança desde o
backup.

Num desastre real, sobram estas conferências:
- o SHA-256 do manifest;
- `storage_files` e `goose_version`;
- a aplicação restaurada;
- os testes de isolamento.

Gravar no manifest a contagem e o hash de cada tabela, para conferir sem a origem, fica como melhoria.

## Fora do escopo / pendente
- **Produção** (BLOCKED):
  - backup gerenciado do banco, com recuperação até um ponto no tempo;
  - papel de backup, agendamento, retenção, cópia fora da conta, RPO e RTO;
  - cópia do bucket R2;
  - repetir o exercício lá antes do primeiro cliente.
- **Backup agendado** e retenção no ambiente local: não fazem sentido para dados sintéticos.
- **Jobs do River restaurados**: são executados de novo (a verificação de documento é idempotente).

## Alternativas consideradas
- **Dump como `solar_owner` com `--enable-row-security`**: recusado, porque o dump sai vazio.
- **Exportação por empresa (ADR 0028) como backup**: recusada, porque não leva arquivos, segredos nem a estrutura e
  não recupera o sistema.
- **Restore sobre o banco existente**: recusado, porque um restore malfeito apagaria os dados bons.
