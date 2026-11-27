# ERD físico — Release 0 (fundação)

Fonte da verdade: `apps/api/db/migrations/*.sql`. Este diagrama acompanha as migrations 00001–00010:
- 00006 altera `auth_resolve_session` (tenant só com membership ativo);
- 00007 cria `security_events` (global, append-only, só INSERT para o papel de execução);
- 00008 adiciona `outbox_events.seq` (identity, cursor do SSE), o trigger `outbox_events_notify`
  (`pg_notify('outbox_events', '')`, sem conteúdo) e `auth_purge_sessions` (SECURITY DEFINER, devolve só a contagem);
- 00009 cria o schema `river` (tabelas do River criadas pelo migrator do River, fora do `public`, sem RLS);
- 00010 endurece `auth_purge_sessions`: corte precisa ser de pelo menos 1 dia atrás.
Convenções (Especificação Técnica §4.5–§4.6): UUID gerado no backend (UUIDv7), `timestamptz` em UTC,
`tenant_id NOT NULL` + `UNIQUE (tenant_id, id)` em toda tabela de empresa, FKs compostas entre tabelas de empresa,
estados como `text` com `CHECK`.

```mermaid
erDiagram
  tenants ||--o{ tenant_memberships : "tem"
  users ||--o{ tenant_memberships : "participa"
  users ||--o{ auth_sessions : "abre"
  tenants ||--o{ auth_sessions : "empresa ativa (opcional)"
  tenant_memberships ||--o{ role_assignments : "(tenant_id, membership_id)"
  roles ||--o{ role_assignments : "papel (sistema ou do tenant)"
  roles ||--o{ permission_grants : "concede"
  permissions ||--o{ permission_grants : "código"
  tenants ||--o{ roles : "papéis customizados"
  tenants ||--o{ audit_events : "trilha"
  tenants ||--o{ outbox_events : "eventos"
  users |o--o{ security_events : "login, logout, bloqueio"
  tenants ||--o{ customers : "PROVISÓRIO"
  customers ||--o{ contacts : "(tenant_id, customer_id)"
  tenant_memberships |o--o{ customers : "responsável (tenant_id, owner_membership_id)"

  tenants { uuid id PK; text name; text status; text timezone }
  users { uuid id PK; text email_normalized UK; text display_name; text password_hash "fora do GRANT SELECT"; text status }
  auth_sessions { uuid id PK; uuid user_id FK; bytea token_hash UK "sha256"; uuid active_tenant_id FK; timestamptz idle_expires_at; timestamptz absolute_expires_at; timestamptz revoked_at }
  tenant_memberships { uuid id PK; uuid tenant_id FK; uuid user_id FK; text status }
  permissions { text code PK; text description }
  roles { uuid id PK; uuid tenant_id "NULL = sistema"; text key; bool is_system "gerado" }
  permission_grants { uuid id PK; uuid role_id FK; uuid tenant_id; text permission_code FK; text scope }
  role_assignments { uuid id PK; uuid tenant_id; uuid membership_id; uuid role_id FK; text scope_type; uuid scope_id; timestamptz expires_at; timestamptz revoked_at }
  audit_events { uuid id PK; uuid tenant_id FK; text actor_type; text action; text resource_type; text outcome; jsonb metadata }
  outbox_events { uuid id PK; bigint seq UK "por tenant"; uuid tenant_id FK; text event_type; uuid aggregate_id; jsonb payload; timestamptz published_at }
  security_events { uuid id PK; text event_type; text outcome; uuid user_id; uuid session_id; text reason_code }
  customers { uuid id PK; uuid tenant_id FK; text kind; text display_name; int version }
  contacts { uuid id PK; uuid tenant_id; uuid customer_id; text name }
```

## Constraints e índices relevantes
| Tabela | Integridade | Índices |
|---|---|---|
| tenant_memberships | `UNIQUE (tenant_id, user_id)`, `UNIQUE (tenant_id, id)` | `(user_id)` para "minhas empresas" |
| roles | `UNIQUE NULLS NOT DISTINCT (tenant_id, key)`, `UNIQUE (tenant_id, id)` | — |
| permission_grants | FK composta `(tenant_id, role_id)` → roles; `UNIQUE (role_id, permission_code)` | — |
| role_assignments | FK composta `(tenant_id, membership_id)`; trigger: papel é de sistema ou do mesmo tenant | `(tenant_id, membership_id)` parcial ativo |
| audit_events | append-only (trigger recusa UPDATE/DELETE/TRUNCATE, inclusive do dono) | `(tenant_id, occurred_at DESC)`, `(tenant_id, resource_type, resource_id)` |
| outbox_events | `attempts >= 0` | `(available_at)` parcial pendente, `(tenant_id, created_at)` |
| customers / contacts | FKs compostas, `version` para concorrência otimista | `(tenant_id, display_name)`, `(tenant_id, customer_id)` |

Índices foram limitados às consultas que já existem; novos índices só com `EXPLAIN (ANALYZE, BUFFERS)` em dados sintéticos.
