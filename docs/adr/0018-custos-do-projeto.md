# ADR 0018 — Release 2 provisório, fatia 3: custos do projeto

- **Data:** 2026-11-29
- **Status:** Aceita como **provisória** (segue o ADR 0016; substituível pelo Pacote MVP)

## Contexto
O Release 2 pede custos simples por projeto (estimado, comprometido, pago). Regra de pronto: "custo mantém origem
e estado". A permissão `project.cost.read` já existia na matriz semeada (proprietário, administrador, financeiro).

## Decisão
- **`project_costs`** (migration 00020): descrição, categoria (`equipment`, `labor`, `service`, `logistics`,
  `fee`, `other`), origem (`manual`, `supplier_quote`, `invoice`, `receipt`, `contract`) com referência, valor em
  centavos (maior que zero), estado, data de pagamento e versão.
  - Origem documental (qualquer uma menos `manual`) exige a referência: número do orçamento, da nota ou do recibo.
- **H29 — Origem imutável:** origem e referência não mudam depois de criadas. Ficam fora do PATCH (corpo estrito:
  enviar `origin` dá 400), e o gatilho `project_costs_guard` recusa a troca no banco.
- **H30 — Estado só avança:** estimado → comprometido → pago, ou cancelado a partir de estimado ou comprometido.
  - Pago e cancelado são definitivos: nenhuma coluna muda (409 `cost_closed`).
  - Valor, descrição e categoria só mudam enquanto estimado. Depois de comprometido, valor diferente → 409
    `invalid_transition`.
  - Pagar exige a data, que não pode estar no futuro no fuso da empresa.
  - Pagamento com valor diferente do comprometido: cancela-se o custo e registra-se outro, para o histórico não
    ser reescrito.
  - Tudo isso vale na API e no gatilho do banco (última barreira).
- **H31 — Custo é valor:** só escopo de empresa. `project.cost.write` (nova) vai para proprietário, administrador e
  financeiro.
  - O handler exige escopo `tenant` mesmo que algum papel receba custos com escopo menor. Vendedor e engenharia
    vinculada recebem 403, e a negação é auditada.
  - A tela mostra o painel só com `project.cost.read` de empresa.
- **Totais:** cada estado é somado à parte (não acumulado); cancelados ficam fora. O vendido (cópia do aceite)
  aparece ao lado.
- Sem exclusão pela aplicação (não há `DELETE` concedido). Sem tempo real nesta fase.

## Evidência
- `TestProjectCostsKeepOriginAndState` cobre:
  - 403 auditado para vendedor e engenharia em listar, criar e alterar;
  - validações da origem, do valor e da categoria;
  - PATCH com `origin` recusado;
  - pular estado, voltar, mudar valor depois de comprometido, pago sem data ou no futuro, mexer em custo pago e
    versão velha;
  - totais (cancelado fora, vendido ao lado);
  - mesmo com um papel da empresa dando custos no escopo de projeto, a engenharia continua 403;
  - como `app_runtime`: troca de origem, volta de estado, valor de custo pago, estimado direto para pago, nota sem
    número e `DELETE` recusados.
- Mutação: tirar a exigência de escopo de empresa faz o teste falhar.
- O financeiro entrou na fixture de testes.
- E2E: a proprietária registra a nota, compromete, paga e vê o total pago (axe sem violações); a engenharia não vê
  "Custos".
- Contrato 0.10.0.
