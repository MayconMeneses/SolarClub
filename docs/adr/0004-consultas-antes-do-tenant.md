# ADR 0004 — Consultas que acontecem antes de existir tenant (login e sessão)

- **Data:** 2026-11-26
- **Status:** Aceita

## Problema
Login (buscar usuário por e-mail), resolução de sessão (buscar pelo hash do token) e "minhas empresas"
acontecem antes de o backend saber o tenant. Com RLS estrita, essas leituras devolveriam zero linhas.

## Opções
1. Tabelas de identidade sem RLS — rejeitada: um bug exporia e-mails e hashes de todos os usuários.
2. Papel separado com BYPASSRLS para autenticação — rejeitada: exige superuser para criar e amplia superfície.
3. **Funções `SECURITY DEFINER` estreitas, donas = papel de migration — escolhida.**

## Decisão
- `auth_find_login(email)` → `user_id, password_hash, status`. E-mail inexistente → zero linhas.
- `auth_resolve_session(token_hash)` → sessão não revogada, dentro dos prazos de inatividade e absoluto, usuário ativo.
- `auth_list_my_memberships()` → empresas do usuário do contexto (`app.user_id`), nunca de um parâmetro.
- Todas com `SET search_path = pg_catalog, public`, `EXECUTE` revogado de PUBLIC e concedido só a `app_runtime`.
- `users.password_hash` não está no GRANT de SELECT do papel de execução: só sai pela função de login.
- `tenants`, `users`, `auth_sessions` e `tenant_memberships` usam `ENABLE ROW LEVEL SECURITY` **sem FORCE**,
  porque as funções acima rodam como dono da tabela. O papel de execução continua sujeito às políticas.
- Políticas: `users` visível para si mesmo e para membros do tenant atual; `auth_sessions` só do próprio usuário;
  `tenant_memberships` e `tenants` só do tenant atual.
- Inserção em `users` é permitida ao papel de execução (cadastro/convite criam identidade global); quem pode
  convidar é decidido pelo backend.

## Complementos (2026-11-26, mesma sessão)
- `auth_resolve_session` (migration 00006) devolve `active_tenant_id` só se o membership do usuário nesse tenant
  e o tenant estiverem ativos; caso contrário a sessão segue válida, mas sem tenant. Sem isso, um membro suspenso
  continuaria acessando a empresa até a sessão expirar.
- As três funções são chamadas em `internal/platform/database/auth.go` (scan explícito), porque o SQLC 1.31.1 não
  infere colunas de funções `RETURNS TABLE`.

## Consequências
- Risco residual: as funções devolvem dados a qualquer sessão do papel de execução que conheça o e-mail
  (hash) ou o token (sessão). É o mínimo necessário para autenticar; rate limit e mensagens não enumeráveis
  ficam na camada HTTP (Fase 2).
- Eventos de segurança sem tenant (falha de login) terão tabela própria na Fase 2.
