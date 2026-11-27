# Matriz RBAC semeada — Release 0 (provisória)

Fonte: Especificação Técnica §5.3–§5.4. Seed em `apps/api/db/migrations/00004_rbac_seed.sql`.
Será substituída pela matriz detalhada do Pacote de Especificação do MVP (ADR 0005). Negar por padrão: o que
não aparece aqui não está concedido.

Escopos: `self` (registros atribuídos ao próprio usuário), `team`, `project`, `tenant`, `shared_resource`.

| Permissão | owner | administrator | commercial_manager | seller | engineering | installation_coordinator | internal_technician | external_contractor | finance | after_sales | customer |
|---|---|---|---|---|---|---|---|---|---|---|---|
| tenant.settings.manage | tenant | tenant | | | | | | | | | |
| tenant.ownership.transfer | tenant | | | | | | | | | | |
| tenant.member.read | tenant | tenant | | | | | | | | | |
| tenant.member.manage | tenant | tenant | | | | | | | | | |
| tenant.role.manage | tenant | tenant | | | | | | | | | |
| tenant.audit.read | tenant | tenant | | | | | | | | | |
| customer.record.read | tenant | tenant | tenant | self | project | project | project | | tenant | tenant | |
| customer.record.write | tenant | tenant | tenant | self | | | | | | | |
| project.cost.read | tenant | tenant | | | | | | | tenant | | |
| proposal.discount.approve | tenant | tenant | team | | | | | | | | |
| document.file.download | tenant | tenant | | | | | | | | | |
| ticket.record.assign | tenant | tenant | | | | | | | | tenant | |
| project.contractor.invite | tenant | tenant | | | | project | | | | | |

## Lacunas conhecidas (dependem do Pacote MVP)
- "R limitado" da matriz original (restrição por campo, ex.: sem margem) não é representável só por código de
  permissão; precisa de regra de campo no backend.
- `document.file.download` para engenharia, campo e pós-venda depende da classificação de documentos.
- Prestador externo e cliente: acesso por concessão explícita com validade (P1 para cliente).
- SaaS Support não é papel de tenant: fluxo de acesso assistido auditado (Fase 2+).
