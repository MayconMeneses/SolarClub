# ADR 0043 — A equipe envia foto no chamado do portal

Situação: provisório, feito em 2026-12-17, escolha do dono. Migration 00036.

## Contexto
Desde a ADR 0033 só o cliente mandava foto no chamado. A equipe não tinha como mostrar, por exemplo, o serviço feito.

## Decisão
- Na conversa do chamado do portal, quem tem `ticket.record.write` no projeto envia "Foto para o cliente" (JPG ou PNG,
  até 10 MB), pelo mesmo caminho da foto do cliente: link de uso único, SHA-256, quarentena e verificação no worker,
  que recusa imagem com metadados (ADR 0034/0036). A tela remove a localização antes do envio.
- Vagas separadas: 5 fotos do cliente e 5 da equipe por chamado; uma não tira vaga da outra.
- Só em chamado do portal (`ticket_not_portal`) e ainda ativo (`ticket_not_active`).
- A foto mostra quem enviou, sem nome nem conta: no portal "Sua foto" ou "Foto da empresa"; para a equipe "Enviada
  pelo cliente" ou "Enviada pela equipe" (`TicketPhoto.from_customer`).
- Cada lado só conclui a própria foto: antes, o cliente que mandasse um SHA-256 errado poderia recusar uma foto que não
  era dele. Agora a foto do outro lado dá 404 e fica como estava. O link de envio da equipe tem propósito próprio e
  revalida `ticket.record.write` e o alcance do projeto ao receber o arquivo.
- No banco (migration 00036): o ramo da conta de portal continua igual; o ramo da equipe exige chamado do portal, ativo,
  da mesma oportunidade. A permissão fica com a API.
- Contrato 0.28.0: `TicketPhoto.from_customer` e as rotas `POST /projects/{projectId}/tickets/{ticketId}/photos` e
  `.../photos/{photoId}/complete`.

## Alternativas descartadas
- Um limite só de 5 por chamado: a equipe poderia esgotar as vagas do cliente.
- Foto da equipe em chamado resolvido: a regra continua a mesma do cliente; a equipe envia antes de resolver.

## Limites
- Foto da equipe não acende "Resposta nova" (ADR 0039); a equipe pode avisar com uma mensagem.
- O nome do arquivo enviado pela equipe chega ao cliente, inclusive no download.
- O teste antigo que esperava a recusa da foto da equipe no banco (`TestTicketPhotoDatabaseGuards`) passou a esperar o
  aceite no chamado ativo; os casos recusados estão em `TestStaffTicketPhotoDatabaseGuards`.
