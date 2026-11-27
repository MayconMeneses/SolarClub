# ADR 0005 — Documentos oficiais ausentes e tabela provisória de clientes

- **Data:** 2026-11-26
- **Status:** Aceita (decisão do proprietário em 2026-11-26: "Seguir só Release 0")

## Contexto
O prompt mestre lista seis documentos oficiais. Só a Especificação Técnica v1.0 (PDF) foi encontrada
(Downloads; busca no perfil do usuário e nas pastas de projeto). Faltam: Pacote de Especificação do MVP v1.0
(PRD, modelo lógico, matriz RBAC, critérios de aceite), `openapi_v1_initial_integradoras_solares.yaml`,
Plano Diretor v6.0, Relatório de Continuidade v7.0 e Relatório SolarClaim.

O Pacote MVP ocupa a posição 2 na hierarquia de decisões, acima da Especificação Técnica. Modelar CRM,
propostas ou projetos sem ele violaria o próprio prompt ("não resolva conflitos importantes por suposição").

## Decisão
1. Construir só a fundação do Release 0, que a Especificação Técnica detalha (§4, §5, §6, §9.2, §10.4, §12.2).
2. Criar `customers` e `contacts` **provisórios**, mínimos, apenas para provar FKs compostas e RLS em tabela
   de negócio. Campos definitivos virão do Pacote MVP, por migrations novas.
3. A matriz RBAC semeada cobre só os domínios existentes e as permissões que a especificação exige como
   concessão explícita. Será substituída pela matriz detalhada do Pacote MVP.

## Hipóteses registradas
- H1: estados como `text` + `CHECK` (não `ENUM` do PostgreSQL), para evoluir por migration sem `ALTER TYPE`.
- H2: sessão com dois prazos (`idle_expires_at`, `absolute_expires_at`) em vez do `expires_at` único da tabela §10.4,
  porque o prompt exige expiração por inatividade e absoluta.
- H3: códigos de permissão no formato `dominio.objeto.acao` (ex.: `document.file.download`), normalizando os
  exemplos da especificação (`document.download`).

## Consequências
- Fases 4 a 7 ficam bloqueadas até os documentos chegarem.
- Quando o Pacote MVP chegar: comparar modelo lógico × estas tabelas, registrar divergências e migrar.
