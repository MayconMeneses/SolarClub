# ADR 0014 — Timeline da oportunidade com eventos automáticos (provisório)

- **Data:** 2026-11-28
- **Status:** Aceita como **provisória** (continuação dos ADRs 0011–0013)

## Contexto
O Release 1 pede "timeline". Até aqui ela era só a lista de atividades digitadas. A auditoria (`audit_events`)
registra as ações, mas sem os dados de negócio (etapa de origem e destino, código da proposta) e com outro propósito
(responsabilização, sem dado pessoal).

## Decisão
- **H22 — Tabela própria** `opportunity_events`, só inclusão, gravada na mesma transação da ação que a gera.
  Tipos: lead cadastrado, mudança de etapa (de/para), troca de responsável (nome do novo), proposta criada, enviada e
  aceita (código e versão), projeto criado (código), documento enviado, verificado ou recusado (nome e motivo),
  tarefa criada e concluída (título).
- **H23 — A timeline junta eventos e atividades** (`GET /opportunities/{id}/timeline`), mais recentes primeiro,
  até 300 itens, no alcance de quem pede (H6). O endpoint de atividades continua existindo.
- **Autor** é o membership de quem agiu; na verificação de documento (worker), quem concluiu o envio, se ainda for
  membro ativo (senão aparece "Sistema").
- Os textos exibidos são montados na tela a partir de `kind` e dos valores; a API não devolve frases prontas.

## Consequências
- Migration 00016, contrato 0.7.0.
- Os eventos guardam nomes (responsável, arquivo, tarefa) como estavam no momento: é histórico, não muda depois.
  Entram no inventário de dados; retenção é decisão do proprietário.
