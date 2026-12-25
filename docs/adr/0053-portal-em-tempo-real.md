# ADR 0053 — Portal do cliente em tempo real

- **Data:** 2026-12-25
- **Status:** Aceita como **provisória** (continuação dos ADRs 0031, 0044 e 0050)

## Contexto
O cliente só via a resposta da empresa, a visita marcada ou um documento novo ao recarregar a página.

## Decisão
- **Canal próprio:** `GET /api/v1/portal/events`, só para conta de portal. O canal da equipe continua fechado para o cliente,
  e o do portal, para a equipe.
- **Só avisa o que o cliente vê:** a cada evento interno do cliente, o servidor remonta o que as telas do portal mostram, pelas
  mesmas funções das rotas, e compara a impressão digital (SHA-256). Observação interna, prioridade, responsável, técnico,
  peça ou chamado aberto pela equipe não geram aviso; o cliente não percebe nem o horário desse trabalho.
- **O aviso não diz nada:** `portal.changed` com `data: {}`. O `id` é a impressão digital, e não a sequência do outbox, que é
  comum a todas as empresas e revelaria o volume de atividade.
- **Sem perda na volta:** ao reconectar, só há aviso se algo mudou. Na primeira conexão há sempre um, para cobrir o que mudou
  enquanto a página abria.
- **O que dispara a conferência:** `ticket.changed` (agora com o cliente no payload interno) e o novo evento interno
  `portal.changed`: documento publicado ou retirado, instalação, equipamento e projeto criado. A equipe não recebe este.
- **Acesso retirado:** a conta é relida no banco a cada aviso; se acabou, a conexão termina e a tela é limpa.
- **Rascunho protegido:** atualização que falha mostra o aviso e mantém a tela. Antes, qualquer falha trocava a página pelo
  erro e apagaria a mensagem em andamento.
- Contrato 0.35.0. Sem migration.

## Alternativas
- Emitir aviso em cada ponto do código só quando a mudança é visível: mais leve, mas cada tela nova da equipe poderia vazar
  ou esquecer um aviso.
- Consultar de tempos em tempos: renovaria a sessão e impediria a saída por inatividade (ADR 0050).

## Limites
- Mudança no nome do cliente ou da empresa não gera aviso; aparece na próxima atualização.
- Remontar as telas custa consultas por conta conectada a cada evento daquele cliente. Adequado ao volume atual; rever se um
  cliente tiver muitos chamados.
- A busca disparada por um aviso renova a sessão, como no canal da equipe.

## Evidência
Ver `docs/CHANGELOG.md`, 2026-12-25.
