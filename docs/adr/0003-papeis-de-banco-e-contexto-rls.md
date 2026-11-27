# ADR 0003 — Papéis de banco e contexto de tenant por transação

- **Data:** 2026-11-26
- **Status:** Aceita
- **Base:** Especificação Técnica §4.4, §4.5, §5.1; prompt mestre §8.

## Problema
O isolamento entre empresas precisa de duas barreiras (autorização no Go e RLS no PostgreSQL), sem que
uma conexão reciclada do pool carregue o tenant de outra requisição, e sem que o papel da aplicação consiga
contornar a RLS.

## Opções consideradas
1. Um único papel para migrations e aplicação — rejeitada: o dono da tabela contorna RLS.
2. `SET app.tenant_id` em nível de sessão — rejeitada: vaza para a próxima requisição que pegar a conexão.
3. **Papéis separados + `set_config(..., true)` dentro de cada transação — escolhida.**

## Decisão
- `solar_owner` (LOGIN, sem superuser): dono do schema, roda as migrations.
- `app_runtime` (NOLOGIN): grupo que recebe todos os GRANTs nas migrations; migrations nunca citam senha nem papel de login.
- `solar_app` (LOGIN, NOSUPERUSER, NOBYPASSRLS, não é dono de nada, membro só de `app_runtime`): usado pela
  aplicação e por todos os testes de isolamento.
- Papéis são criados pelo bootstrap do ambiente (`scripts/dev-db.ps1` em dev), não pelas migrations.
- Toda transação define `app.tenant_id` e `app.user_id` com `set_config(..., true)`, válidos só até o fim da
  transação. As políticas usam `app_current_tenant()` = `NULLIF(current_setting('app.tenant_id', true), '')::uuid`:
  a conexão devolvida ao pool fica com `''`, que vira NULL e não casa com nenhuma linha.
- Única porta de acesso no Go: `database.InTenantTx` (tenant + usuário), `InUserTx` (só usuário) e
  `InAnonymousTx` (nenhum). `InTenantTx` recusa tenant nulo antes de abrir transação.
- O tenant vem sempre da sessão resolvida no servidor; nenhum `tenant_id` de request é fonte de autoridade.
  As consultas de escrita usam `app_current_tenant()` no próprio SQL em vez de receber `tenant_id` por parâmetro.
- Tabelas com `tenant_id` usam `ENABLE` + `FORCE ROW LEVEL SECURITY` (exceções no ADR 0004), FKs compostas
  `(tenant_id, x_id)` e `UNIQUE (tenant_id, id)`.

## Consequências
- RLS é defesa adicional: protege contra consulta esquecida sem filtro, não contra uma aplicação comprometida
  que defina o tenant que quiser. A autorização por grant continua obrigatória no backend.
- FKs não passam por RLS; por isso a FK composta é a barreira real contra referência entre tenants (testada).
- Testes em `apps/api/internal/platform/database` provam o comportamento com o papel `solar_app`.
