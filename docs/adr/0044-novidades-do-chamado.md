# ADR 0044 — O portal avisa toda novidade do chamado

Situação: provisório, feito em 2026-12-22, escolha do dono. Migration 00037. Amplia o ADR 0039.

## Contexto
Só mensagem escrita acendia o aviso no portal (ADR 0039). Foto da equipe, visita marcada ou remarcada e chamado resolvido
passavam em silêncio, e a visita cancelada sumia sem explicação (limites dos ADR 0042 e 0043).

## Decisão
- Novidade é: mensagem da equipe, foto da equipe já verificada, visita marcada, remarcada ou cancelada, e chamado
  resolvido. O portal diz qual, e na visita mostra a data e o período.
- **Sem tabela de avisos:** a novidade é calculada das mensagens, dos documentos e do histórico do chamado, depois da marca
  de leitura desta conta (`portal_ticket_reads`). `unread` continua no contrato e é verdadeiro quando `news` tem algo.
- **Uma linha por visita, com a situação de agora:** marcada e depois remarcada sem o cliente ver é "marcada", com a data
  nova. Visita já concluída não é novidade. Reabrir o chamado tira o aviso de resolvido.
- **Mudança interna não avisa:** o histórico passa a guardar `visit_moved`, verdadeiro só quando muda data ou período.
  Trocar técnico ou serviço, triagem, responsável e início da visita não avisam. Motivo do cancelamento, resolução e nomes
  não saem do servidor.
- **Responder não apaga aviso de visita.** No ADR 0039, responder marca tudo como lido. A visita cancelada sai da lista, e o
  aviso é o único lugar que conta ao cliente; ele só some com "Marcar como visto".
- A hora de mensagem, evento e verificação passa a ser `clock_timestamp()`. Com `now()` (início da transação), um evento que
  esperava a trava do chamado podia ficar com hora anterior à marca de leitura, e o cliente não seria avisado.
- Contrato 0.29.0: `PortalTicket.news` (`kind`, `happened_at`, `visit`).

## Alternativas descartadas
- Tabela de notificações gravada a cada ação: repetiria o que o histórico já guarda e poderia divergir dele.
- Avisar em todo `work_order_updated`: revelaria ao cliente a troca de técnico ou de serviço.

## Limites
- Não avisa fora do portal: e-mail e WhatsApp continuam adiados.
- Chamado que passa a "Aguardando você" sem mensagem não avisa; a equipe deve escrever o que espera.
- Visita marcada e cancelada sem o cliente ver aparece como cancelada.
- Remarcações anteriores à 00037 não têm a marca e não avisam. Os outros acontecimentos antigos ainda não vistos avisam uma
  vez.
