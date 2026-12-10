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
| tenant.data.export | tenant | tenant | | | | | | | | | |
| customer.record.read | tenant | tenant | tenant | self | project | project | project | | tenant | tenant | |
| customer.record.write | tenant | tenant | tenant | self | | | | | | | |
| project.cost.read | tenant | tenant | | | | | | | tenant | | |
| proposal.discount.approve | tenant | tenant | team | | | | | | | | |
| document.file.download | tenant | tenant | tenant | self | project | | | | | | |
| document.file.read | tenant | tenant | tenant | self | project | | | | | | |
| document.file.upload | tenant | tenant | tenant | self | project | | | | | | |
| ticket.record.assign | tenant | tenant | | | | | | | | tenant | |
| ticket.record.read | tenant | tenant | | | | project | project | | | tenant | |
| ticket.record.write | tenant | tenant | | | | project | project | | | tenant | |
| project.contractor.invite | tenant | tenant | | | | project | | | | | |
| opportunity.record.read | tenant | tenant | tenant | self | | | | | | | |
| opportunity.record.write | tenant | tenant | tenant | self | | | | | | | |
| proposal.record.read | tenant | tenant | tenant | self | | | | | tenant | | |
| proposal.record.write | tenant | tenant | tenant | self | | | | | | | |
| proposal.acceptance.record | tenant | tenant | tenant | self | | | | | | | |
| project.record.read | tenant | tenant | tenant | self | project | project | project | | tenant | tenant | |
| project.member.manage | tenant | tenant | tenant | | | | | | | | |
| project.pending.read | tenant | tenant | tenant | self | project | project | | | | | |
| project.pending.write | tenant | tenant | tenant | | project | project | | | | | |
| project.fact.record | tenant | tenant | | | project | | | | | | |
| project.cost.write | tenant | tenant | | | | | | | tenant | | |
| project.site.write | tenant | tenant | tenant | | project | | | | | | |
| project.survey.write | tenant | tenant | tenant | | project | | | | | | |
| checklist.template.manage | tenant | tenant | | | | | | | | | |
| project.checklist.write | tenant | tenant | tenant | | project | project | project | | | | |
| project.installation.write | tenant | tenant | | | | project | | | | | |
| project.installation.exception | tenant | tenant | | | | | | | | | |
| project.asset.write | tenant | tenant | | | | project | project | | | project | |
| customer.portal.invite | tenant | tenant | | | | | | | | | |
| document.customer.publish | tenant | tenant | | | | | | | | | |
| customer.portal.read | | | | | | | | | | | self |
| customer.portal.ticket | | | | | | | | | | | self |

Permissões comerciais da Fase 4 (provisórias, ADR 0011, migration 00011). `self` = registros em que a pessoa é a
responsável; propostas e projetos herdam a posse da oportunidade. Escopo `project` ainda dá acesso a nada (não existe
vínculo com projeto): a API tratava como negado. Desde o ADR 0016, em projetos, `project` = projetos em que a pessoa
está vinculada (`project_members`), vistos sem valores; no comercial continua negado. Pendências e fatos externos
(ADR 0017, migration 00019) seguem o mesmo alcance do projeto; o vendedor só lê. Custos (ADR 0018, migration 00020)
exigem escopo de empresa, mesmo para quem vê o projeto. Site/UC e vistoria (ADR 0019, migration 00021): leitura pelo
alcance do projeto; `document.file.download` da engenharia vale só para foto do local e conta de luz dos projetos
vinculados (contrato fica fora); `document.file.upload` da engenharia (ADR 0020) envia só foto do local, em imagem,
pelo projeto. Modelos de checklist (ADR 0021, migration 00023): só proprietário e administrador escrevem. Checklist no projeto (ADR 0022, migration 00024): leitura pelo alcance
do projeto; aplicar e responder com `project.checklist.write`. Instalação (ADR 0023, migration 00026): leitura pelo alcance do
projeto; conduzir com `project.installation.write`; concluir sem checklist só com `project.installation.exception`
(escopo de empresa), com motivo e auditoria. Equipamentos (ADR 0024, migration 00027): `project.asset.write`.

## Lacunas conhecidas (dependem do Pacote MVP)
- "R limitado" da matriz original (restrição por campo, ex.: sem margem) não é representável só por código de
  permissão; precisa de regra de campo no backend.
- `document.file.download` para campo e pós-venda depende da classificação de documentos (engenharia: ADR 0019).
- Prestador externo e cliente: acesso por concessão explícita com validade (P1 para cliente).
- Portal do cliente (ADR 0031, migration 00031): o papel `customer` só tem `customer.portal.read` e
  `customer.portal.ticket` (ADR 0032, migration 00032) com escopo `self`, que vale apenas para o cliente ligado à conta. Conta de portal é barrada em toda rota da equipe, e a equipe em toda
  rota do portal (`TestPortalAccountBlockedOnEveryStaffRoute`).
- SaaS Support não é papel de tenant: fluxo de acesso assistido auditado (Fase 2+).
- Ordens de serviço (ADR 0027): agendar e trocar o técnico com `ticket.record.assign`; remarcar, mudar o estado e
  registrar o resultado com `ticket.record.write`; leitura dentro do chamado (`ticket.record.read`).
