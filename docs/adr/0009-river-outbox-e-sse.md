# ADR 0009 — River, outbox e SSE

- **Data:** 2026-11-27
- **Status:** Aceita (implementação de ADR-013 e ADR-015; Especificação Técnica §8.4, §9.1, §9.2)

## River
- `github.com/riverqueue/river` v0.51.2 e `riverdriver/riverpgxv5` v0.51.2 (09/11/2026). Dependências novas trazidas:
  `riverdriver`, `rivershared`, `rivertype` (mesma versão) e `tidwall/gjson` 1.20.0, `tidwall/match` 1.2.0,
  `tidwall/pretty` 1.2.1, `tidwall/sjson` 1.2.5.
- Tabelas no schema **`river`** (migration 00009 cria o schema e os privilégios padrão para `app_runtime`).
  As tabelas são criadas pelo **migrator do River** (`go run ./cmd/migrate river-up`, papel dono), nunca pelo Goose
  e nunca no start do worker. Conferido no código: `rivermigrate.Config.Schema` espera o schema existente.
- **Risco aceito:** tabelas do River sem RLS (a RLS quebraria o River). Argumentos de job levam só IDs, nunca PII
  nem credenciais; qualquer consulta do papel de execução pode ler os argumentos de todas as empresas.
- `cmd/worker` roda como `solar_app` (testado). Parada suave com prazo de 30 s; o que passar volta para a fila.
- Primeiro job real: `sessions.purge_expired` (periódico, 1 h, na partida) via função `auth_purge_sessions`
  SECURITY DEFINER que devolve só a contagem (padrão do ADR 0004). Retenção: 30 dias após expirar/revogar.
  O chamador não amplia o efeito: a 00010 recusa corte posterior a "agora − 1 dia" (um corte no futuro
  deslogaria todo mundo). Testado.
- Job de empresa (quando existir): refaz o contexto com `database.InTenantTx` a partir dos argumentos e revalida
  o recurso. Job ligado a mudança de negócio vai na mesma transação (`client.InsertTx`) — testado com rollback.

## Outbox → SSE
- `outbox_events` é a fonte durável. Migration 00008 adiciona `seq` (identity) e um trigger por instrução com
  `pg_notify('outbox_events', '')` **sem conteúdo**: qualquer ouvinte do canal recebe o aviso, de qualquer empresa.
- **Ordem:** `seq` não segue a ordem de commit; um evento com `seq` menor confirmado depois pode ser pulado por um
  leitor. Por isso eventos SSE são **avisos para recarregar dados**, nunca a fonte da verdade; o cliente recarrega ao
  reconectar. Sem `Last-Event-ID`, o stream começa do evento mais recente (não reenvia histórico).
- SSE é só leitura: não marca `published_at` (com várias réplicas cada uma "consumiria" o evento). `published_at`
  fica para despacho externo futuro.
- Um `Hub` por processo da API: uma conexão `LISTEN` dedicada, reconexão com espera de 1 s a 30 s, aviso geral após
  reconectar; inscrições com buffer 1 e envio não bloqueante (cliente lento não trava o hub).
- `GET /api/v1/events`: exige sessão e empresa ativa; a cada aviso ou heartbeat (25 s) **revalida a sessão** pelo hash
  do token (revogada, expirada, token girado na troca de empresa ou membership suspenso → encerra); lê com RLS
  da empresa, em transação curta (nenhuma conexão presa pelo stream); envia só tipos do mapa de visibilidade
  (`tenant.member.revoked` exige `tenant.member.read`); dados: `seq`, `type`, `aggregate_id`, `occurred_at`.
- **O stream não renova a inatividade da sessão**: nem o heartbeat nem a abertura/reconexão (a rota usa
  `RequireSessionNoRenew`). Só requisições reais renovam; uma aba aberta não mantém a sessão viva até o prazo
  absoluto, mesmo atrás de proxy que recicla conexões longas. Testado (`TestStreamDoesNotRenewIdleTimeout`).
- A rota SSE fica fora do prazo de 30 s das rotas comuns; o shutdown fecha um canal (`RegisterOnShutdown`) que
  encerra os streams (sem isso o `Shutdown` esperaria até o prazo). Escrita com prazo de 10 s por bloco.
- Primeiro evento real: revogar membro grava `tenant.member.revoked` na mesma transação da revogação.
- **Atualização (ADR 0010):** antes de encerrar por mudança na sessão, o servidor envia `event: session.changed`
  (`data: {}`); o cliente fecha o `EventSource` e recarrega a sessão sem depender de perceber o fim da conexão
  (o WebKit atrás de proxy não percebia). Contrato 0.3.1.

## Frontend
`useRealtime`: `EventSource` só com empresa ativa; fecha ao sair do layout; evento invalida só as consultas mapeadas;
`EventSource` fechado de vez (resposta ≠ 200) recarrega a sessão e o fluxo normal decide (401 → entrada; sem
empresa → escolha de empresa, com o cache da empresa anterior descartado).

## Não medido
Escala: a cada aviso (NOTIFY) e a cada heartbeat (25 s), cada stream aberto faz uma transação para revalidar a
sessão e outra para carregar permissões e ler os eventos — cerca de 4 comandos por stream. Com N streams, N vezes
isso por aviso. Não medido; reavaliar (ex.: revalidação menos frequente, filtro por empresa no aviso) com carga real.
