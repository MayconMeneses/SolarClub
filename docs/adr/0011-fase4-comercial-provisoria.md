# ADR 0011 — Fase 4 (comercial para projeto) provisória, sem o Pacote MVP

- **Data:** 2026-11-27
- **Status:** Aceita como **provisória** (decisão do proprietário em 2026-11-27: "Sim, provisório")

## Contexto
O Pacote de Especificação do MVP (PRD, modelo lógico, matriz RBAC detalhada, critérios de aceite) continua ausente
(ADR 0005). A Especificação Técnica v1.0 define o Release 1 só em linhas gerais: clientes e contatos progressivos;
leads/oportunidades com responsável, atividades e próxima ação; propostas com versões imutáveis; aceite cria
projeto sem redigitação; timeline, tarefas, documentos e painel de exceções. Gate: "uma venda aprovada vira projeto
mantendo versão, itens, documentos e valores da proposta". Entidades P0 (§11): Customer, Contact, Lead, Opportunity,
Activity, Task, Proposal, ProposalVersion, ProposalLine, Acceptance. Matriz §5.4: Vendedor só vê o que é atribuído
a ele e não vê custo/margem.

## Decisão
Construir o caminho mínimo do Release 1, **marcado como provisório**, para ser comparado ao Pacote MVP quando
chegar (divergências viram migrations novas, nunca edição das antigas):
cliente/contato → oportunidade (responsável, próxima ação) → atividades → proposta com versões imutáveis →
aceite cria o projeto com cópia dos itens e valores.

**Fora desta fase:** documentos (não há armazenamento de arquivos), tarefas, painel de exceções, Site/Unidade
Consumidora, produtos/kits, alçada de desconto, portal do cliente, eventos comerciais no tempo real (SSE).
Por isso o gate da especificação fica **parcial**: versão, itens e valores verificados; documentos NOT_RUN.

## Hipóteses (rever com o Pacote MVP)
- **H4 — Lead e oportunidade são a mesma entidade** (`opportunities`), com etapa `lead` no início. Etapas:
  `lead → qualified → proposal → negotiation → won | lost`. `lost` exige motivo. `won` só pelo aceite de proposta.
- **H5 — Cliente progressivo:** obrigatório só tipo (pessoa/empresa) e nome. Contatos: nome obrigatório, e-mail e
  telefone opcionais. Sem CPF/CNPJ, endereço ou dados de consumo (entram com Site/UC no Release 2).
- **H6 — Escopo "self" do Vendedor** = registros em que ele é o responsável (`owner_membership_id`). Atividades e
  propostas herdam a posse da oportunidade; projetos herdam a da oportunidade de origem. Fora do alcance → 404
  (não revela existência). Papéis com escopo `project` (engenharia, campo) continuam negados até existir vínculo
  com projeto.
- **H7 — Vendedor cria registros sempre em seu nome**; só quem tem escopo de empresa escolhe outro responsável.
- **H8 — Código sequencial por empresa:** propostas `P-000001`, projetos `PRJ-000001`, por contador na tabela
  `tenant_counters` com bloqueio de linha. Número consumido por transação desfeita não volta (pode haver lacuna).
- **H9 — Dinheiro em centavos (`bigint`), moeda única BRL.** Quantidade com até 3 casas. Total da linha =
  quantidade × preço unitário, arredondado para o centavo (meio para cima). Total da versão = soma das linhas. O
  servidor calcula; totais enviados pelo cliente são ignorados.
- **H10 — Sem desconto, custo ou margem nas linhas** nesta fase: a restrição por campo da matriz (Vendedor sem
  custo/margem) ainda não é representável, então esses campos não existem.
- **H11 — Versões:** cada proposta tem versões numeradas; só a versão em `draft` pode ser editada; `send` congela
  (`sent`); para mudar, cria-se nova versão a partir da última. O banco recusa alterar ou apagar versão e itens que
  não estejam em `draft` (gatilho). Uma proposta tem no máximo uma versão em rascunho e uma aceita.
- **H12 — Aceite:** só de versão `sent` com validade não vencida. Na mesma transação: versão `accepted`,
  oportunidade `won`, projeto criado com cópia dos itens e totais da versão (snapshot), auditoria e outbox.
  Repetir o aceite da mesma versão devolve o mesmo projeto (idempotente); aceitar outra versão da mesma proposta
  depois disso → 409.
- **H13 — Concorrência:** atualizações por `PATCH` levam o campo `version`; se o registro mudou, 409
  `version_conflict` (Especificação §8.2).
- **H14 — Atividades são só de inclusão** (sem editar nem apagar), como registro do que aconteceu.

## Consequências
- Novas permissões: `opportunity.record.read/write`, `proposal.record.read/write`, `proposal.acceptance.record`,
  `project.record.read`. Concessões em migration nova (padrão do 00004).
- Contrato 0.4.0. Nenhum evento comercial vai para o SSE: o filtro atual é por permissão e não por posse, e
  mandar eventos de outros vendedores vazaria dados (H6).
- Os dados pessoais novos (contatos) entram no inventário de dados.
