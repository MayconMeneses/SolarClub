# ADR 0039 — Aviso de resposta nova no portal

Situação: provisório, feito em 2026-12-15, pedido do dono. Migration 00034.

## Contexto
Sem e-mail (provedor adiado), o cliente só descobre que a empresa respondeu se abrir o portal e reler as conversas.
A equipe já tem o inverso ("Cliente aguarda resposta", ADR 0032).

## Decisão
- **Por conta de portal, não por cliente:** um cliente pode ter várias contas; a leitura de uma pessoa não apaga o
  aviso da outra. Tabela `portal_ticket_reads` (conta, chamado, `read_up_to`), com RLS forçada.
- **Resposta nova** = mensagem da equipe com data depois do `read_up_to` desta conta. Mensagem do próprio cliente
  não conta.
- **Marcar como lida é um pedido explícito** (POST com CSRF), nunca efeito de buscar a lista: a lista é buscada de
  novo sozinha (fotos em verificação, foco da janela) e o aviso sumiria antes de ser visto.
- **A marca vai até a última mensagem que a tela mostrou**, não até "agora": resposta que chegou entre a tela abrir e
  o clique continua nova. O servidor nunca deixa a marca passar da última mensagem do chamado nem voltar atrás; o banco
  também recusa voltar atrás e marca em chamado de outro cliente.
- Responder também marca como lido, até a própria mensagem.
- Marcar como lido não gasta o limite de envios do portal (ler não inunda a equipe).
- As marcas não entram na exportação de dados essenciais: são controle de uso, não dado do negócio.

## Alternativas descartadas
- Guardar no navegador (localStorage): proibido pelo dono (nada de dado privado no navegador) e não segue a pessoa
  entre aparelhos.
- Marcar ao abrir a tela: some sem ser visto quando a lista recarrega sozinha.
- Um aviso por cliente: uma pessoa lendo apagaria o aviso da outra.

## Evidência
Ver o CHANGELOG de 2026-12-15.

## Limites
- Não avisa fora do portal (e-mail ou WhatsApp continuam adiados).
- Mudança de estado do chamado (por exemplo, resolvido) sem mensagem não gera aviso. Ampliado no ADR 0044.
