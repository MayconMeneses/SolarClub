# ADR 0032 — Chamados pelo portal do cliente

Situação: provisório, aceito pelo dono em 2026-12-10 ("pode continuar pelo portal"). Migration 00032.

## Contexto
O portal (ADR 0031) só mostrava projetos e documentos. O dono pediu que o cliente também abra e acompanhe chamados. O
chamado interno (ADR 0026) tem nota, próxima ação, responsável e resolução, escritos para a equipe e não para o cliente.

## Decisão
- **O cliente só vê o que foi escrito para ele**: o próprio texto, um estado simplificado (recebido, em atendimento,
  aguardando você, resolvido) e a conversa. Nota, resolução, próxima ação, prioridade, responsável e nomes da equipe não
  saem na resposta da API.
- **Conversa separada** (`ticket_messages`), em vez de expor as notas que já existem: elas nasceram internas, e mostrar
  uma por engano não teria volta. A tela da equipe avisa que o cliente lê. Só inclusão, sem editar nem apagar.
- **Só chamados abertos pelo portal** (`opened_via = 'portal'`) aparecem lá. Os da equipe continuam internos.
- **Padrões do servidor**: prioridade normal e próxima ação "Responder ao cliente" até o dia seguinte. O cliente não
  escolhe prioridade.
- **O texto do cliente não muda**: a equipe não edita título nem descrição de chamado do portal.
- **Resolvido não recebe mensagem**: o cliente abre outro. A reabertura continua com a equipe.
- **Limites**: 10 chamados ativos por cliente e 20 envios a cada 10 minutos por conta (em memória, por processo, como o
  do login).
- Permissão nova `customer.portal.ticket` (papel `customer`, escopo `self`). A equipe responde com `ticket.record.write`.
- **Segunda barreira no banco**: gatilhos recusam origem "portal" de quem não é conta de portal, projeto de outro
  cliente, autor trocado e mensagem em chamado interno ou encerrado.
- A lista de chamados ativos marca "Cliente aguarda resposta" quando a última palavra é do cliente.

## Consequências
- A resolução não chega sozinha ao cliente: a equipe precisa contar o desfecho na conversa antes de resolver. A tela diz.
- A exportação ganha `chamado_mensagens.csv`.
- Foto anexada ao chamado: feita no ADR 0033. Ficam para depois: aviso por e-mail (depende do provedor). Escolha do equipamento: feita no ADR 0035.
