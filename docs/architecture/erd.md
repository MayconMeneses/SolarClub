# ERD físico — Release 0 (fundação) e Fase 4 provisória

Fonte da verdade: `apps/api/db/migrations/*.sql`. Este diagrama acompanha as migrations 00001–00010:
- 00006 altera `auth_resolve_session` (tenant só com membership ativo);
- 00007 cria `security_events` (global, append-only, só INSERT para o papel de execução);
- 00008 adiciona `outbox_events.seq` (identity, cursor do SSE), o trigger `outbox_events_notify`
  (`pg_notify('outbox_events', '')`, sem conteúdo) e `auth_purge_sessions` (SECURITY DEFINER, devolve só a contagem);
- 00009 cria o schema `river` (tabelas do River criadas pelo migrator do River, fora do `public`, sem RLS);
- 00010 endurece `auth_purge_sessions`: corte precisa ser de pelo menos 1 dia atrás;
- 00011–00013 (Fase 4 **provisória**, ADR 0011): oportunidades e atividades, contador por empresa, propostas com
  versões e itens imutáveis depois de enviados (gatilhos), projetos com cópia dos itens do aceite;
- 00014 (ADR 0012, provisória): tarefas da oportunidade; concluída é imutável (gatilho);
- 00015 (ADR 0013, provisória): documentos da oportunidade; estados só avançam (gatilho), chave empresa/documento (CHECK);
- 00016 (ADR 0014, provisória): eventos da timeline da oportunidade, só inclusão;
- 00017: função de limpeza de documentos abandonados;
- 00018 (ADR 0016, provisória): vínculo de pessoas ao projeto (`project_members`).
- 00019 (ADR 0017, provisória): pendências e protocolos (`project_pendings`) e fatos externos com evidência (`project_facts`).
- 00020 (ADR 0018, provisória): custos do projeto (`project_costs`), origem imutável e estado que só avança.
- 00021 (ADR 0019, provisória): site/UC do cliente (`customer_sites`), vínculo com o projeto (`project_sites`) e vistorias (`site_surveys`).
- 00022 (ADR 0020, provisória): engenharia envia foto do local pelo projeto (só permissão).
- 00023 (ADR 0021, provisória): modelos de checklist (`checklist_templates`), versões imutáveis depois de publicadas (`checklist_versions`) e itens (`checklist_items`).
- 00024 (ADR 0022, provisória): checklist aplicado ao projeto (`project_checklists`) e respostas (`checklist_responses`); vistoria com checklist aberto não fica realizada.
- 00025 (ADR 0022, provisória): conclusão do checklist reconfere a foto no banco.
- 00026 (ADR 0023, provisória): instalação (`installations`), equipe (`installation_assignments`), agenda (`installation_visits`) e checklist ligado à instalação.
- 00027 (ADR 0024, provisória): equipamentos com número de série (`serialized_assets`) e histórico só de inclusão (`asset_events`).
- 00028 (ADR 0026, provisória): chamados de pós-venda (`service_tickets`) e trilha só de inclusão (`ticket_events`).
- 00029 (ADR 0027, provisória): ordens de serviço do chamado (`work_orders`) e `ticket_events.work_order_id`.
- 00030 (ADR 0028, provisória): permissão `tenant.data.export` (sem tabela nova).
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
  customers ||--o{ opportunities : "(tenant_id, customer_id)"
  tenant_memberships ||--o{ opportunities : "responsável"
  opportunities ||--o{ opportunity_activities : "só inclusão"
  opportunities ||--o{ proposals : "(tenant_id, opportunity_id)"
  proposals ||--|{ proposal_versions : "número 1..n; 1 rascunho e 1 aceita no máximo"
  proposal_versions ||--o{ proposal_lines : "imutáveis fora do rascunho"
  proposal_versions ||--o| projects : "aceite (único por versão)"
  opportunities ||--o| projects : "único por oportunidade"
  projects ||--o{ project_items : "cópia dos itens"
  tenants ||--o{ tenant_counters : "P- e PRJ-"
  opportunities ||--o{ opportunity_tasks : "concluída não reabre"
  opportunities ||--o{ documents : "projeto mostra os da oportunidade"
  opportunities ||--o{ opportunity_events : "timeline, só inclusão"
  projects ||--o{ project_members : "acesso da engenharia e do campo"
  projects ||--o{ project_pendings : "aberta exige próxima ação"
  projects ||--o{ project_facts : "um por tipo, só inclusão"
  projects ||--o{ project_costs : "origem imutável"
  customers ||--o{ customer_sites : "dados progressivos"
  projects ||--o| project_sites : "um site do mesmo cliente"
  projects ||--o{ site_surveys : "realizada é definitiva"
  tenants ||--o{ checklist_templates : "nome único, arquivável"
  checklist_templates ||--|{ checklist_versions : "1 rascunho no máximo; publicada é imutável"
  checklist_versions ||--o{ checklist_items : "só mudam no rascunho"
  projects ||--o{ project_checklists : "versão fixada"
  checklist_versions ||--o{ project_checklists : "só publicada"
  site_surveys |o--o{ project_checklists : "realizada exige concluído"
  project_checklists ||--o{ checklist_responses : "uma por item; concluído é definitivo"
  documents |o--o{ checklist_responses : "foto do local verificada"
  projects ||--o{ installations : "uma ativa por projeto"
  installations ||--o{ installation_assignments : "só vinculados ao projeto"
  installations ||--o{ installation_visits : "dia e período únicos"
  installations |o--o{ project_checklists : "concluir exige concluído ou exceção"
  projects ||--o{ serialized_assets : "serial imutável"
  serialized_assets |o--o| serialized_assets : "substitui (guarda o anterior)"
  serialized_assets ||--o{ asset_events : "só inclusão"
  projects ||--o{ service_tickets : "estados da §11.4; fechado é definitivo"
  serialized_assets |o--o{ service_tickets : "só instalado ao abrir"
  service_tickets ||--o{ ticket_events : "só inclusão"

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
  opportunities { uuid id PK; uuid tenant_id; uuid customer_id; uuid owner_membership_id; text stage; bigint estimated_value_cents; int version }
  opportunity_activities { uuid id PK; uuid tenant_id; uuid opportunity_id; text kind; text body; timestamptz occurred_at }
  proposals { uuid id PK; uuid tenant_id; uuid opportunity_id; text code }
  proposal_versions { uuid id PK; uuid tenant_id; uuid proposal_id; int number; text status; int revision; bigint total_cents }
  proposal_lines { uuid id PK; uuid tenant_id; uuid version_id; int position; numeric quantity; bigint unit_price_cents; bigint total_cents }
  projects { uuid id PK; uuid tenant_id; text code; uuid proposal_version_id; bigint total_cents }
  project_items { uuid id PK; uuid tenant_id; uuid project_id; int position; bigint total_cents }
  tenant_counters { uuid tenant_id PK; text name PK; bigint last_value }
  documents { uuid id PK; uuid tenant_id; uuid opportunity_id; text kind; text content_type; bigint size; bytea sha256; text storage_key; text status }
  opportunity_tasks { uuid id PK; uuid tenant_id; uuid opportunity_id; text title; date due_date; uuid assignee_membership_id; text status }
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
| customers / contacts | FKs compostas, `version` para concorrência otimista | `(tenant_id, display_name)`, `(tenant_id, customer_id)`, `(tenant_id, owner_membership_id, id)` |
| opportunities | etapa com CHECK; perdida exige motivo; fechada tem `closed_at`; `version` | `(tenant_id, owner_membership_id, id)`, `(tenant_id, customer_id)` |
| opportunity_activities | aplicação só tem SELECT/INSERT | `(tenant_id, opportunity_id, occurred_at DESC)` |
| proposals / proposal_versions / proposal_lines | código único por empresa; total da linha = round(qtd × preço) (CHECK); gatilhos recusam mudar versão/itens fora do rascunho; índices parciais: 1 rascunho e 1 aceite por proposta | `(tenant_id, opportunity_id)` |
| projects / project_items | únicos por versão aceita e por oportunidade; aplicação só tem SELECT/INSERT | — |

Índices foram limitados às consultas que já existem; novos índices só com `EXPLAIN (ANALYZE, BUFFERS)` em dados sintéticos.
