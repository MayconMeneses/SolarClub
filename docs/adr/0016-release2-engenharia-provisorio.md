# ADR 0016 — Release 2 (engenharia e prontidão) provisório: vínculo ao projeto e acesso por projeto

- **Data:** 2026-11-28
- **Status:** Aceita como **provisória** (decisão do proprietário: seguir o Release 2 pela Especificação Técnica)

## Contexto
O Release 2 da Especificação Técnica pede: unidade consumidora e vistoria; checklists versionados com origem dos
requisitos; protocolos e pendências com a distribuidora como registros acompanháveis (sem envio automático a
portais); custos simples por projeto (estimado/comprometido/pago). Regra de pronto: "pendência tem responsável,
estado, fonte e próxima ação; custo mantém origem e estado". Até aqui, os papéis com escopo de projeto
(engenharia, coordenação de instalação, técnico interno) eram negados em tudo, porque não existia vínculo com
projeto.

## Ordem das fatias
1. **Vínculo ao projeto e acesso por projeto** (esta entrega).
2. Pendências e protocolo com a distribuidora.
3. Custos.
4. Unidade consumidora e vistoria.
5. Checklists versionados (modelos escritos pela empresa; o sistema não traz conteúdo de NR-10/NR-35).

## Decisão (fatia 1)
- Tabela `project_members` (ProjectMember da §11), migration 00018. Vincular é idempotente; desvincular apaga o
  vínculo e o acesso some na hora.
- **Acesso a projetos separado do acesso comercial.** O `authorize` do comercial continua aceitando só "tenant" e
  "self": a engenharia segue negada (403) em clientes, oportunidades e propostas. Para projetos há `projAccess`:
  empresa vê todos; vendedor ("self") vê os da venda dele; escopo de projeto vê só os projetos em que está vinculado.
- **H24 — Quem vincula:** `project.member.manage` com escopo de empresa para proprietário, administrador e gestor
  comercial.
- **H25 — "R técnico":** quem acessa só por escopo de projeto recebe o projeto e os itens **sem valores**
  (`unit_price_cents`, `total_cents` nulos). Cliente aparece só pelo nome.
- Documentos do projeto para a engenharia ficam para a fatia 4 (hoje a engenharia não vê documentos).
- Sem tempo real para telas de projeto nesta fase: a regra `owned` do SSE cobre só o escopo "self" (ADR 0015).

## Evidência
`TestProjectMembershipGrantsProjectScope` (sem vínculo 404; vendedor não vincula; com vínculo vê sem valores;
comercial continua 403; desvincular corta na hora; auditoria; mutação sem o filtro de vínculo detectada). E2E
"engenharia vinculada vê o projeto sem valores e não entra no comercial". Contrato 0.8.0.
