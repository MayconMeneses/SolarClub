# ADR 0050 — Chamados em tempo real para a equipe

- **Data:** 2026-12-24
- **Status:** Aceita como **provisória** (continuação dos ADRs 0009, 0015 e 0026)

## Contexto
A equipe só via a resposta do cliente ao recarregar a página. O canal de avisos (SSE) já existia, mas não cobria chamados,
porque a regra de alcance não tratava o escopo de projeto (ADR 0016).

## Decisão
- Toda mudança do chamado grava `ticket.changed` no outbox, na mesma transação: abertura, atualização, responsável, ordem de
  serviço, mensagem dos dois lados, foto concluída e avaliação.
- **Alcance:** exige `ticket.record.read`. Escopo de empresa recebe todos; escopo de projeto recebe só os dos projetos a que
  a pessoa está vinculada **no momento do envio**. O payload interno guarda projeto e responsável da venda e nunca sai.
- **Sem consulta por relógio:** toda requisição comum renova a sessão, então consultar de tempos em tempos impediria a saída
  por inatividade. O aviso só faz a tela buscar de novo quando algo mudou.
- **Edição aberta não é atropelada:** o formulário grava a versão que a pessoa abriu. Se outro mudou o registro, a tela avisa
  e o servidor recusa. Antes, com a lista atualizada sozinha, a gravação apagaria a mudança do outro.
- Contrato 0.32.0 (descrição do `/events`). Sem migration.
- **Baixar arquivo não derruba os avisos:** o download por `location.assign` conta como navegação e encerra a conexão no
  Firefox e no WebKit, sem erro; no WebKit ela ainda aparece como aberta. Documentos, fotos e a exportação agora são buscados e
  entregues pela memória da aba (`shared/download.ts`), sem navegar, sem cache e com aviso de erro na tela se
  falhar. Um link comum de download não serviu: o WebKit de teste o ignora em HTTPS com certificado de teste. O comercial (ADR 0015) tinha o mesmo defeito.
- **Conexão encerrada em silêncio:** a cada 5 segundos, sem ir à rede, a tela confere se o navegador fechou a conexão; se
  fechou, reconecta e busca de novo o que está aberto. Conexão recusada pelo servidor não é tentada de novo.

## Limites
- Só para a equipe. O portal do cliente ganhou canal próprio no ADR 0053.
- A busca disparada por um aviso é uma requisição comum e renova a sessão, como já acontece no comercial (ADR 0015).
- Aviso de foto sai quando o envio termina; daí a tela confere sozinha até a verificação acabar, como antes.

## Evidência
Ver `docs/CHANGELOG.md`, 2026-12-24.
