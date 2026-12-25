# Histórico de mudanças

## 2026-12-25 — Portal do cliente se atualiza sozinho (ADR 0053)
- Resposta, foto, visita marcada ou cancelada, chamado resolvido, documento publicado ou retirado, instalação e equipamento
  aparecem na tela do cliente sem recarregar. Trabalho interno da empresa não gera aviso.
- Atualização que falha não troca mais a página pelo erro: a mensagem que o cliente está escrevendo continua lá.
- Contrato 0.35.0 (`GET /api/v1/portal/events`). Sem migration.
- Evidência: suíte do servidor PASS; Vitest 161, typecheck e lint PASS. E2E do portal 12 de 12 PASS (Chromium, celular, Firefox
  e WebKit). Oito falhas provocadas: cinco detectadas direto; nas outras três há uma segunda proteção, e a falha só aparece
  (e é detectada) com as duas desligadas.

## 2026-12-25 — Baixar arquivo não corta mais os avisos em tempo real (ADR 0050)
- No Firefox e no WebKit, baixar documento, foto ou exportação encerrava a conexão de avisos sem erro, e a tela parava de se
  atualizar. O defeito valia também para o comercial (ADR 0015). Agora o arquivo é buscado e entregue pela memória da aba.
- Falha no download aparece na tela; exportação que falha no meio vira erro, não ZIP inválido. Se o navegador fechar a
  conexão calado, a tela percebe em 5 segundos, reconecta e busca o que perdeu.
- Evidência: 5 testes novos; Vitest 158, typecheck e lint PASS. E2E dos cinco fluxos que baixam arquivo PASS em Chromium,
  celular, Firefox e WebKit; varredura de links PASS no Chromium.

## 2026-12-25 — Peças usadas na visita (ADR 0052)
- Na ordem de serviço em execução, a equipe registra peça, quantidade e unidade. Tirar uma peça não apaga: fica no
  histórico. Sem preço nem estoque; o cliente não vê. A exportação ganhou `ordem_pecas.csv`.
- Contrato 0.34.0. Migration 00040.
- Evidência: testes do servidor PASS e 5 falhas provocadas de propósito, todas detectadas. E2E do chamado com peças PASS em
  Chromium, celular, Firefox e WebKit.

## 2026-12-24 — Vistoria aparece na agenda de campo (ADR 0051)
- A vistoria agendada aparece na agenda junto com instalações e visitas, com link direto. O técnico vê só as dos projetos
  a que está vinculado.
- Contrato 0.33.0. Sem migration.
- Evidência: testes do servidor PASS e 2 falhas provocadas de propósito, detectadas. E2E da engenharia com a vistoria na
  agenda PASS em Chromium, celular, Firefox e WebKit.

## 2026-12-24 — Chamados se atualizam sozinhos para a equipe (ADR 0050)
- Chamado aberto pelo cliente, mensagem, foto, avaliação e mudança feita por colega aparecem na tela da equipe sem
  recarregar. Cada pessoa só recebe aviso do que pode ver; o técnico, só dos projetos a que está vinculado.
- Quem está editando um chamado ou uma ordem de serviço é avisado se outra pessoa mudar o registro, e a gravação não apaga
  a mudança dela.
- Contrato 0.32.0. Sem migration. No portal, a tela do cliente não se atualiza sozinha.
- Evidência: 2 testes novos no servidor (alcance e ações do portal) e 2 nas telas, PASS; testes de avisos, chamados e portal
  do servidor PASS. E2E do portal, do chamado e do tempo real PASS em
  Chromium, celular, Firefox e WebKit (os dois últimos depois da correção do download, acima).

## 2026-12-24 — O formulário só fecha com os dados novos na tela
- Equipamento, chamado, ordem de serviço, pendência, local e vistoria: depois de salvar, o formulário fechava antes da
  releitura, e o registro antigo voltava por instantes com os botões ativos. Agora fecha quando os dados novos chegam.
- Evidência: 2 testes novos, que falham sem a correção (equipamento; chamado e ordem de serviço); Vitest 146, typecheck e
  lint PASS. E2E de pendência, local, vistoria, instalação, equipamento, chamado e ordem de serviço PASS em Chromium,
  celular, Firefox e WebKit.
- Limite: no WebKit, o teste de pendência, local e vistoria falhou duas vezes por tempo com a máquina sobrecarregada e
  passou com `E2E_AXE_ALL=1`, que dobra o prazo e inclui o axe (7,3 min).

## 2026-12-24 — Salvar e continuar sem falso conflito
- Proposta e modelo de checklist: salvar e, em seguida, enviar ou publicar não mostra mais "Outra pessoa alterou este
  registro". A tela usa a revisão devolvida pela gravação, sem esperar a releitura.
- Modelo de checklist: o que é digitado logo depois de salvar não some. Mudança feita por outra pessoa continua aparecendo.
- Checklist do projeto, chamado e instalação: os botões que gravam o mesmo registro esperam a gravação em curso.
- ADRs 0002 e 0029 e o runbook de testes não citam mais a pasta local de senhas e backups.
- Evidência: 7 testes novos, que falham sem a correção; Vitest 144, typecheck e lint PASS. E2E de proposta e modelo de
  checklist PASS em Chromium, celular, Firefox e WebKit; de instalação e chamado, PASS em Chromium, celular e Firefox.
- Instalação e chamado no WebKit ficaram BLOCKED neste envio (tempo esgotado com a máquina sem memória; a versão anterior
  também falhava). Repetidos na entrada acima: PASS.

## 2026-12-24 — Página do cliente no celular estreito e documentos sem caminhos locais
- Cliente com oportunidade de título longo não faz mais a página rolar para o lado (de 320 a 1920 px). No celular, a etapa
  e o valor descem para a linha de baixo quando não cabem ao lado do título.
- Este histórico, o roteiro da demonstração e o runbook de backup não citam mais a pasta local de senhas e backups.
- Evidência: o teste novo falhava antes da correção (417 px a mais em 320 px); depois, PASS em
  Chromium, celular, Firefox e WebKit. Vitest 137, typecheck e lint PASS.
- Defeito antigo visto nos testes, corrigido na entrada acima: salvar o rascunho da proposta e enviar em seguida pode dar conflito de
  versão (409). Falhou uma vez no Firefox e passou na repetição.

## 2026-12-24 — Dez melhorias de uso (ADR 0046 a 0049, migrations 00038 e 00039)
- Técnico interno e coordenador de instalação enviam e veem a foto do local nos projetos deles, e concluem o checklist que
  a exige. Outros documentos continuam fechados. Abrir projeto não grava mais negação falsa na auditoria.
- Projeto: atalhos para as seções e formulários recolhidos em botões; nenhum campo foi removido. Clicar num chamado,
  pendência ou visita abre o projeto já no ponto certo.
- Listas: busca em Clientes, Oportunidades e Projetos; selo "Atrasada" em Oportunidades; etapa da instalação em Projetos.
- Telefone, e-mail e endereço viram links (ligar, escrever, abrir o mapa). O mapa abre no Google Maps, com o endereço, só
  quando a pessoa toca.
- Portal: mensagem e foto ficam atrás do botão "Responder" de cada chamado.
- Proposta enviada ou aceita tem versão para imprimir ou salvar em PDF. Contrato 0.31.0.
- Vendedor que também é técnico: além das próprias vendas, alcança a foto do local no projeto de um colega a que esteja
  vinculado. A linha da agenda abre o projeto na instalação ou no próprio chamado.
- Evidência, sobre `aac7ba4`: Go com banco e `-race`, 84 testes de API em partes e mais 8 pacotes PASS (a rodada única estourou o
  prazo com a máquina disputada e apontou um defeito no papel duplo, corrigido); Vitest 137, typecheck e lint PASS; E2E
  completo PASS em Chromium (30), celular (27), Firefox (27) e WebKit (25).

## 2026-12-24 — Visitas de pós-venda na agenda de campo (ADR 0045, sem migration)
- A Agenda e o Início mostram, na mesma lista, os dias de instalação e as visitas de pós-venda abertas, com situação e
  pessoas. Filtro por pessoa e aviso quando alguém está em dois projetos no mesmo horário. Contrato 0.30.0.
- Quem não vê chamados (vendedor, financeiro, engenharia, gerente comercial) continua vendo só as instalações.
- Dentro do dia, a ordem passa a ser dia inteiro, manhã, tarde (antes, a tarde vinha primeiro).
- Evidência: Go com banco, 9 pacotes ok; teste novo com 9 sabotagens, 9 detectadas; Vitest 135 (13 novos), typecheck e
  lint PASS; E2E de instalação e de chamado PASS em Chromium, celular, Firefox e WebKit (8/8), com axe e larguras. O aviso
  de mesmo horário, o filtro e o Início foram testados com a tela montada, não nos navegadores.

## 2026-12-22 — A demonstração não encerra programas de outros projetos
- `demo.ps1` encerrava qualquer programa nas portas 4180 e 8080. Agora só encerra os próprios processos, usa a porta
  18080 para a API e, se a porta for de outro programa, para com um aviso.
- Evidência: servidor alheio na 4180 sobreviveu a `stop` e a `start`, que recusou; `start` com as portas livres PASS.


## 2026-12-22 — O portal avisa toda novidade do chamado (ADR 0044, migration 00037)
- Além da mensagem, o cliente é avisado de foto da equipe, visita marcada, remarcada ou cancelada (com data e período) e
  chamado resolvido. Contador "N com novidade"; o aviso some com "Marcar como visto". Contrato 0.29.0.
- Troca de técnico ou serviço, triagem, responsável e início da visita não avisam; motivo do cancelamento não aparece.
- Responder ao chamado não apaga mais aviso de visita. Horas de mensagem, evento e verificação usam `clock_timestamp()`.
- Evidência: Go com banco, 9 pacotes ok; teste novo com 10 sabotagens, 10 detectadas; Vitest 122, typecheck e lint PASS;
  E2E do portal PASS em Chromium, Firefox, celular e WebKit (12 cenários), com axe.
- O teste longo do portal falhou no celular em 4 de 13 execuções com o computador de desenvolvimento sem memória (0,6 GB
  livres): o PostgreSQL registrou zero esperas por trava e até 6,5 s num "ping". Com memória livre, 3/3 em cerca de 1 min.
  Os prazos do teste não foram alterados.


## 2026-12-22 — Vulnerabilidades conhecidas do Go e do x/net
- O passo `govulncheck` do CI reprovava vários envios. Causa: GO-2026-7038, 7049, 7051 e 7052, alcançadas pelo código.
  Corrigido com Go 1.27.5 (era 1.27.4) e `golang.org/x/net` 0.64.0 (era 0.62.0); `golang.org/x/crypto` foi a 0.60.0
  por exigência do `x/net`. Sem mudança no código.
- Evidência: `govulncheck` v1.10.0 local de "4 vulnerabilities" para "No vulnerabilities found"; Go com banco, 9
  pacotes ok; `npm audit` de produção sem achados; E2E de login e portal nos 4 navegadores PASS (56/56).
- Não explicado: alguns envios com as versões antigas passaram no mesmo passo.


## 2026-12-19 — A equipe envia foto no chamado do portal (ADR 0043, migration 00036)
- Na conversa do chamado do portal, a equipe manda "Foto para o cliente" pelo mesmo caminho da foto do cliente
  (localização removida na tela, SHA-256, quarentena e verificação). 5 vagas do cliente e 5 da equipe; só em chamado do
  portal ainda ativo. Cada foto diz quem enviou ("Sua foto"/"Foto da empresa" no portal; "Enviada pelo cliente"/
  "Enviada pela equipe" no projeto). Cada lado só conclui a própria foto. Contrato 0.28.0.
- A lista de chamados do projeto confere de novo a cada 2 s enquanto há foto em verificação, como o portal.
- Corrigido: no celular, o campo de foto alargava o cartão do chamado (rolagem lateral).
- Evidência: Go com banco, 9 pacotes ok; 2 testes novos com 7 sabotagens, 7 detectadas; teste antigo da regra do
  banco atualizado de propósito (ADR 0043); Vitest 115, typecheck e lint PASS; E2E do portal com teste novo, em
  Chromium, Firefox, celular e WebKit PASS (12/12), com axe nas duas telas.


## 2026-12-16 — Visita técnica no chamado do portal (ADR 0042)
- O cliente vê no chamado a data, o período e a situação das visitas agendadas ou em andamento; técnico, serviço,
  resultado e motivo de cancelamento ficam só com a equipe. Campo `visits` em `PortalTicket`, contrato 0.27.0.
  Sem migration.
- Evidência: Go com banco, 9 pacotes ok; teste novo procura os textos internos na resposta do portal; 5 sabotagens
  válidas, 5 detectadas (uma sexta não simulava vazamento e foi trocada); Vitest 111, typecheck e lint PASS; E2E do
  portal em Chromium, Firefox, celular e WebKit PASS (8/8), com axe no portal com visita.


## 2026-12-16 — Painel das avaliações do atendimento (ADR 0041)
- Na página de chamados, a seção "Avaliação do atendimento" mostra, em 30 dias, 90 dias ou 12 meses: média com uma
  casa, quantas de cada nota, média por responsável atual e as 100 avaliações mais recentes. Mesmo alcance da lista de
  chamados. Rota `GET /api/v1/tickets/ratings`, contrato 0.26.0. Sem migration.
- Evidência: Go com banco, 9 pacotes ok; teste novo com 5 sabotagens válidas, 5 detectadas (uma sexta não alterou o
  código e não conta); Vitest 109, typecheck e lint PASS; E2E do portal em Chromium, Firefox, celular e WebKit PASS
  (8/8), com axe no painel; E2E do chamado da equipe em Chromium e Firefox PASS.


## 2026-12-16 — O cliente avalia o atendimento (ADR 0040, migration 00035)
- No chamado resolvido, o cliente dá nota de 1 a 5 e um comentário opcional pelo portal; uma avaliação por chamado,
  que não muda. A equipe vê a nota no chamado do projeto, com a data da resolução avaliada. Entra na exportação
  (`chamado_avaliacoes.csv`). Contrato 0.25.0.
- Evidência: Go com banco, 9 pacotes ok; teste novo com 7 sabotagens, 7 detectadas; Vitest 104, typecheck e lint
  PASS; E2E do portal em Chromium, Firefox, celular e WebKit PASS (8/8), com axe nas duas telas com a avaliação.


## 2026-12-15 — Aviso de resposta nova no portal (ADR 0039, migration 00034)
- O cliente vê "Resposta nova da empresa" no chamado e a contagem ao lado de "Chamados". O aviso fica até ele marcar
  como lida ou responder; vale por conta (outra pessoa do mesmo cliente tem o seu). Contrato 0.24.0.
- Evidência: Go com banco, 9 pacotes ok; teste novo com 7 sabotagens, 7 detectadas; Vitest 96, typecheck e lint
  PASS; E2E do portal em Chromium, Firefox, celular e WebKit PASS (8/8), com axe na tela com o aviso.


## 2026-12-14 — Bateria completa de E2E
- Todos os E2E nos 4 navegadores (Chromium, Firefox, celular e WebKit), um por vez: 100 PASS, 0 FAIL, 28 pulados
  de propósito (capturas sob demanda; links e desempenho só no Chromium desktop; axe no WebKit só com `E2E_AXE_ALL=1`).
  Inclui as mudanças de fotos, equipamento no chamado e limite por convite.


## 2026-12-14 — Revisão de segurança do portal (ADR 0038)
- Revisão rota por rota do portal (relatório na seção 9 de `docs/security/revisao-release4.md`).
- Corrigido: com um link de convite, era possível testar à vontade se um e-mail tinha conta na plataforma. Agora são
  5 tentativas por convite por hora, além do limite por IP.
- Evidência: teste novo com sabotagem detectada; Go com banco, 9 pacotes ok.


## 2026-12-14 — PDF fica como chega (ADR 0037)
- Decisão do dono: o PDF não é limpo, para não anular assinaturas digitais nem alterar o documento recebido.
  Sem mudança de código.

## 2026-12-14 — Toda foto enviada pela equipe sem a localização (ADR 0036)
- A remoção da localização (ADR 0034) passa a valer para toda foto JPG ou PNG, de qualquer tipo de documento: conta
  de luz, contrato e outro, além da foto da vistoria. A tela remove; o servidor recusa a que chegar com ela. PDF segue
  como chega.
- Evidência: Go com banco, 9 pacotes ok; 3 sabotagens na regra do servidor, 3 detectadas; Vitest 96, typecheck e lint
  PASS. E2E não rodado nesta mudança (a tela só deixou de depender do tipo escolhido; nenhum E2E envia foto suja).

## 2026-12-14 — O cliente aponta o equipamento no chamado (ADR 0035)
- Ao abrir chamado no portal, o cliente pode escolher o equipamento com problema (opcional): só os instalados nos
  projetos dele, com tipo, fabricante e número de série; módulos ficam fora. A equipe vê no chamado.
- Correção: a lista de chamados do projeto abria com a versão guardada de minutos antes e não mostrava o chamado que
  o cliente acabou de abrir. Agora busca de novo ao abrir.
- Contrato da API em 0.23.0.
- Evidência: Go com banco, 9 pacotes ok; teste novo de isolamento com 8 sabotagens (7 detectadas; a do filtro de
  cliente na consulta é coberta pelo filtro de projeto, que também é conferido); Vitest 96, typecheck e lint PASS;
  E2E do portal em Chromium, celular e WebKit PASS. No Firefox, 2 falhas por lentidão (o computador estava
  sobrecarregado e reiniciou no meio) e depois 2 aprovações seguidas do teste do chamado.

## 2026-12-10 — Foto da vistoria sem a localização (ADR 0034)
- A "Foto do local" em JPG ou PNG, enviada pela equipe, também perde os metadados antes do envio; o servidor recusa e
  apaga a que chegar com eles.
- Evidência: Go com banco, 9 pacotes ok; 4 sabotagens detectadas; Vitest 96, typecheck e lint PASS; E2E de documentos e
  da vistoria em Chromium, Firefox, celular e WebKit PASS (8).

## 2026-12-10 — Ver a foto do chamado na tela
- Cliente e equipe abrem a foto no próprio chamado (Ver/Ocultar), sem baixar.
- Evidência: typecheck, lint e Vitest (96) PASS; E2E do portal em Chromium, Firefox, celular e WebKit PASS (8), com a
  imagem carregada em pé, acessibilidade e sem dado guardado no navegador.

## 2026-12-10 — Foto do chamado sem a localização (ADR 0034)
- A tela remove os metadados da foto (localização, modelo do celular, textos) antes de enviar, sem recomprimir; fica
  só a orientação. O servidor confere e recusa a foto que chegar com eles, apagando o arquivo.
- Evidência: ver a tabela do ADR 0034.

## 2026-12-10 — Foto no chamado do portal (ADR 0033, migration 00033)
- Cliente: no chamado, envia fotos (JPG ou PNG, até 10 MB, 5 por chamado) e baixa as próprias.
- Equipe: vê e baixa a foto na conversa do chamado. Ela não entra nos documentos da venda.
- `documentos.csv` da exportação ganhou a coluna `ticket_id`. Contrato da API em 0.22.0.
- Evidência: Go com banco, 9 pacotes ok, com 5 testes novos e 13 mutações detectadas; migration subida, descida e
  subida; Vitest 83, typecheck e lint PASS; E2E em Chromium, celular e WebKit com 75 PASS e Firefox com 25 PASS (os
  pulados são os testes de captura de tela).

## 2026-12-10 — Tela inicial mostra o que pede atenção
- Saiu o texto desatualizado e a lista de permissões aberta. Entraram, conforme o acesso de cada um: pendências
  comerciais, atendimento pós-venda, pendências atrasadas dos projetos e próximos dias de campo. As permissões ficam
  recolhidas em "O que posso fazer nesta empresa". Sem mudança na API.
- Corrigido durante o teste: Chamados abria com a cópia antiga da lista carregada no Início; agora busca sempre ao abrir.

## 2026-12-10 — Demonstração completa com dados fictícios
- `demo.ps1 start` agora usa banco próprio (`solar_demo`) e o preenche pela API: 8 clientes em todas as etapas do funil,
  3 projetos, instalação concluída, custos, chamados e portal. `demo.ps1 reset` apaga só esse banco e recomeça.
- Roteiro em `docs/DEMONSTRACAO.md`. O que existia no `solar_dev` não foi tocado.
- Evidência: `reset` e `start` executados (o segundo não duplica), entrada conferida pelos 7 usuários no Chromium.

## 2026-12-10 — Chamados pelo portal do cliente (ADR 0032, migration 00032)
- Cliente: no portal, abre chamado em projeto dele, acompanha a situação e conversa com a empresa.
- Equipe: responde pela tela do projeto; a lista de chamados marca "Cliente aguarda resposta". Nota interna, resolução,
  responsável e próxima ação continuam só da equipe.
- A exportação ganhou `chamado_mensagens.csv`. Contrato da API em 0.21.0.
- Evidência:
  - Go com banco: 9 pacotes ok, com 4 testes novos e 11 mutações detectadas; migration subida, descida e subida;
  - Vitest, typecheck e lint: PASS;
  - E2E completo: Chromium, celular e WebKit com 73 PASS e 2 falhas; Firefox com 25 PASS. As falhas: `color-contrast`
    medido no meio da transição de cor (teste corrigido, depois 12 de 12 em três repetições) e o tempo estourado do
    chamado de pós-venda no WebKit, por falta de memória da máquina (isolado: PASS).

## 2026-12-10 — Testes de segurança que faltavam (job forjado e portal)
- Só testes; nenhum defeito encontrado e nenhum código de produção alterado:
  - job de verificação com a empresa errada no argumento não toca o documento de outra empresa (pendência da §13.4);
  - conta de portal revogada em Membros perde o acesso na hora, inclusive pelo link de download já emitido;
  - resgates simultâneos do mesmo convite criam uma conta só.
- Evidência: Go com banco, 9 pacotes ok, e mutações detectadas. Tirar só o filtro de conta ativa na consulta do
  portal não quebra o teste, porque a sessão revogada já perde a empresa (duas camadas).

## 2026-12-07 — Exportação inclui o portal do cliente (ADR 0028 e 0031)
- O ZIP de dados essenciais ganhou três arquivos:
  - `portal_convites.csv`: sem o hash do token;
  - `portal_contas.csv`;
  - `documentos_publicados.csv`.
- A tela de exportação passou a citar o acesso ao portal.
- Evidência:
  - Go com banco: 9 pacotes ok. `TestTenantExports` confere a contagem de cada arquivo contra o banco, e o teste novo
    `TestPortalDataInTenantExport` confere os registros, a ausência do token e do hash, e a recusa (403) à conta de
    portal;
  - mutações detectadas: hash exportado, tabela ausente e `LIMIT 0`.

## 2026-12-07 — Portal do cliente (ADR 0031, migration 00031)
- Equipe:
  - na tela do cliente, gera um link de convite (uso único, 72 h, mostrado uma vez só), vê contas e convites e
    cancela convite;
  - nos documentos verificados, publica no portal ou tira de lá.
- Cliente:
  - cria o acesso pelo link `/convite#…`; o token sai da barra de endereço e não fica no navegador;
  - entra pelo login normal e cai em `/portal`;
  - vê os próprios projetos, com a situação da instalação, e baixa os documentos publicados. Não vê valores, equipe
    nem histórico interno.
- Barreira nos dois sentidos, no servidor e na tela: conta de portal não abre tela nem rota da equipe, e a equipe
  não abre o portal.
- API: nova rota pública de resgate, com `Origin` exigido, limite por IP e resposta única 410. Rotas `/portal/*`,
  publicação, convites e link de download com propósito próprio, que revalida a publicação.
- Relatório de segurança: adendo na seção 6. O escopo do pentest independente aumenta.
- Evidência:
  - Go com banco: 9 pacotes ok. Inclui os 3 testes do portal e as mutações descritas no adendo;
  - Vitest: 71 PASS. Inclui guarda de rota e tela de resgate, com mutações detectadas;
  - E2E `portal.spec.ts`: PASS no Chromium, no celular, no WebKit e no Firefox;
  - Firefox completo: 24 PASS;
  - Chromium, celular e WebKit completo: 70 PASS e 2 falhas por tempo esgotado no WebKit, nos testes longos
    "engenharia vinculada" e "chamado de pós-venda", com 0,9 GB livres. Isolados, os dois passaram no WebKit.

## 2026-12-07 — E2E local com 2 navegadores em paralelo
- Investigação do teste longo "engenharia vinculada", que estourava o prazo nas rodadas completas:
  - sem defeito no sistema: no trace, toda requisição respondeu 2xx em menos de 0,6 s, e nenhuma ficou pendente;
  - com 3 workers e cerca de 1 GB livre, o WebKit levou até 5,8 s num preenchimento e 8,5 s num clique, e o teste
    passou de 240 s; sozinho, ele leva cerca de 40 s no Chromium;
  - a tela "Carregando…" era só a página no meio de uma recarga quando o prazo acabou.
- `playwright.config.ts`: 2 workers por padrão, ajustável com `E2E_WORKERS`. Nenhum prazo nem asserção mudou.
- Evidência (Chromium, celular e WebKit):
  - com 3 workers: rodadas com 8, 1 e 2 falhas, todas por prazo, em 13 a 18 min;
  - com 2 workers: duas rodadas seguidas com 69 PASS, em 9,7 min cada.

## 2026-12-07 — E2E em banco próprio (achado F5, ADR 0030)
- `apps/web/e2e/run.mjs` apaga e recria o banco `solar_e2e` a cada execução, com os papéis e permissões de
  `solar_dev`. A demonstração (`solar_dev`) e os testes Go (`solar_test`) não recebem mais dado do E2E.
- Evidência:
  - contagem de todas as tabelas de `solar_dev` igual antes e depois de duas passadas completas (mesmo hash);
  - Firefox: 23 PASS;
  - Chromium, celular e WebKit: 1ª passada 61 PASS e 8 falhas; 2ª passada 68 PASS e 1 falha. Todas por tempo
    esgotado, com a máquina com 1,4 GB livres. Só o teste longo "engenharia vinculada" falhou nas duas passadas;
    isolado, passou no Chromium e no celular.

## 2026-12-06 — Release 4: revisão de segurança e testes de regressão (ADR 0030)
- Relatório: `docs/security/revisao-release4.md`. Traz o modelo de ameaças por fronteira, os casos bloqueadores da
  §13.4 com a evidência de cada um e os achados.
- `TestEveryRouteEnforcesSessionCSRFAndOrigin`: em toda rota, exige sessão, recusa escrita de outra origem e recusa
  escrita sem token CSRF.
- O download termina sempre na extensão do tipo verificado (extensão dupla, achado F1).
- CI: novo job `seguranca`, com versões fixadas:
  - govulncheck;
  - `npm audit` das dependências de produção;
  - Semgrep para código e segredos;
  - SBOM CycloneDX da web e da API.
- Dependências de desenvolvimento: `cross-spawn` 7.1.2 (crítica), ESLint 10.16.0 e typescript-eslint 8.74.0.
- Teste de login do Vitest estabilizado: só o prazo de espera mudou.
- Exportação recusa navegação vinda de outro site (`Sec-Fetch-Site`), sem gravar auditoria (achado F6).
- Regressão:
  - `go vet` OK e Go com banco PASS em 9 pacotes;
  - Vitest 62 PASS;
  - E2E com 69 PASS (Chromium, celular, WebKit) e 23 PASS (Firefox).

## 2026-12-04 — Release 4: backup criptografado e exercício de restore (ADR 0029)
- `scripts/backup.ps1`:
  - banco inteiro (`pg_dump -Fc`), arquivos dos documentos e chaves;
  - gpg AES-256, com uma frase-senha para os dados e outra para as chaves;
  - manifest com o SHA-256 de cada arquivo cifrado;
  - os backups ficam fora do OneDrive e do repositório.
- `scripts/restore.ps1`:
  - restaura só num banco novo `solar_restore_*` e numa pasta vazia;
  - confere o manifest antes de decifrar.
- `scripts/restore-check.ps1`, com o código de saída como gate. Compara origem e destino em:
  - contagem e conteúdo de cada tabela;
  - migrations, RLS, políticas, gatilhos e GRANTs;
  - SHA-256 de cada anexo.
- `scripts/restore-drill-client.mjs`: prova na aplicação restaurada a sessão antiga, o CSRF, os links assinados, uma
  escrita nova e os downloads íntegros.
- Exercício local: PASS. Restore com verificação em 11 s.
  - Os casos de chaves perdidas e os negativos se comportaram como esperado.
  - Produção continua BLOCKED.
- Runbook: `docs/runbooks/backup-e-restore.md`.

## 2026-12-04 — Release 4 provisório: exportação de dados essenciais e da auditoria (ADR 0028)
- `GET /api/v1/exports/data` e `GET /api/v1/exports/audit`: ZIP com um CSV por conjunto, lido num único retrato do
  banco, sem cópia guardada. Auditoria gravada antes do envio; fórmulas neutralizadas.
- Permissão `tenant.data.export` (migration 00030) para proprietário e administrador; auditoria com
  `tenant.audit.read`. Contrato 0.19.0.
- Tela: página "Exportação" com os dois downloads.

## 2026-12-03 — Release 4 provisório, fatia 7b: ordens de serviço do chamado (ADR 0027)
- Migration 00029: `work_orders` (agendada → em execução → concluída; cancelada com motivo; finais não mudam), ligada
  ao chamado. O chamado não resolve com ordem aberta, e chamado resolvido não aceita ordem. Eventos das ordens na
  trilha do chamado (`ticket_events.work_order_id`).
- Agendar e trocar técnico com `ticket.record.assign`; estado e resultado com `ticket.record.write`. Técnico de ordem
  aberta não é desvinculado do projeto. Contrato 0.18.0.
- Tela: bloco "Ordens de serviço" em cada chamado do projeto.

## 2026-12-03 — Release 4 provisório, fatia 7a: chamados de pós-venda (ADR 0026)
- Migration 00028: `service_tickets` (estados da §11.4; responsável do "atribuído" em diante; próxima ação com data
  enquanto ativo; resolução ao resolver; fechado definitivo) e `ticket_events` (trilha só de inclusão). Gatilho no banco.
- Permissões `ticket.record.read` e `ticket.record.write` (pós-venda na empresa; coordenador e técnico nos projetos
  vinculados). Responsável com `ticket.record.assign`. Contrato 0.17.0.
- Telas: painel "Chamados de pós-venda" no projeto e página "Chamados" (ativos no alcance da pessoa).

## 2026-12-02 — Armazenamento Cloudflare R2 (ADR 0025)
- Driver `STORAGE_DRIVER=s3` (minio-go) para o Cloudflare R2: gravação com limite e SHA-256 antes de subir, uso único,
  bucket privado (o navegador só fala com a API). API e worker conferem o bucket ao iniciar.
- Testes contra servidor S3 em memória (gofakes3, só teste). Runbook `docs/runbooks/cloudflare-r2.md`.
- Antivírus continua pendente: documentos em produção ainda não ligam.

## 2026-12-01 — Release 3 provisório, fatia 6b: equipamentos com número de série (ADR 0024)
- Migration 00027: `serialized_assets` (serial imutável; instalado → substituído | anulado) e `asset_events` (só
  inclusão). Substituir guarda o anterior ligado ao novo; o mesmo serial não fica instalado duas vezes na empresa.
- Permissão `project.asset.write` (coordenador, técnico interno e pós-venda nos projetos vinculados). Contrato 0.16.0.
  Tela: painel "Equipamentos" no projeto.

## 2026-12-01 — Release 3 provisório, fatia 6a: instalação, equipe e agenda (ADR 0023)
- Migration 00026: `installations` (planejada → equipe confirmada → material conferido → em campo ↔ bloqueada →
  concluída | cancelada), `installation_assignments` (só vinculados ao projeto) e `installation_visits` (dias de campo).
- Conclusão exige checklist ligado concluído e nenhum aberto, salvo exceção autorizada (proprietário e administrador),
  com motivo e auditoria própria. Gatilhos no banco.
- Permissões `project.installation.write` (coordenador de instalação no projeto) e `project.installation.exception`.
  Contrato 0.15.0. Telas: painel "Instalação" no projeto e página "Agenda".

## 2026-12-01 — Cobertura dos checklists (ADR 0022)
- Migration 00025: a conclusão do checklist confere de novo, no banco, que cada foto ainda é foto verificada do projeto.
- Testes novos: reconferência da foto na conclusão (API e banco) e papéis (gestor comercial, financeiro, técnico
  interno, coordenador de instalação). axe no WebKit sem violações.

## 2026-12-01 — Release 2 provisório, fatia 5b: checklist no projeto (ADR 0022)
- Migration 00024: `project_checklists` (versão fixada, ligação opcional com vistoria, aberto → concluído |
  cancelado) e `checklist_responses` (resposta atual com autor e data; foto só verificada do projeto).
- Vistoria com checklist aberto não fica realizada; cancelar a vistoria cancela o checklist. Gatilhos no banco.
- Permissão `project.checklist.write` (empresa; engenharia, coordenador de instalação e técnico interno no
  projeto). Contrato 0.14.0. Tela: painel "Checklists" no projeto.

## 2026-12-01 — Release 2 provisório, fatia 5a: modelos de checklist versionados (ADR 0021)
- Migration 00023: `checklist_templates`, `checklist_versions` (rascunho → publicada, imutável no banco) e
  `checklist_items` (conferência, texto ou foto; obrigatório ou não). Publicar exige itens e a origem dos requisitos.
- Permissão `checklist.template.manage` (proprietário e administrador). Contrato 0.13.0.
- Tela "Checklists": criar modelo, editar o rascunho, publicar com confirmação, criar versão nova, arquivar. Aviso
  fixo: o conteúdo é da empresa; o sistema não fornece regras técnicas nem de segurança.

## 2026-12-01 — Release 2 provisório, fatia 4b: fotos da vistoria pela engenharia (ADR 0020)
- Envio de documento pelo projeto (vai para a oportunidade de origem, mesmo fluxo de verificação). A engenharia
  vinculada envia só foto do local, em JPG ou PNG; recebimento e conclusão usam o alcance por projeto com filtro de
  tipo. Migration 00022 e contrato 0.12.0.
- Tela: "Enviar foto" nos documentos do projeto para a engenharia.

## 2026-11-29 — Release 2 provisório, fatia 4a: local/UC, vistoria e documentos para a engenharia (ADR 0019)
- Migration 00021: `customer_sites` (só o nome é obrigatório; o resto fica "não informado", nunca zero),
  `project_sites` (um site do mesmo cliente por projeto) e `site_surveys` (agendada → realizada | cancelada,
  definitivas; realizada exige data, telhado e resultado).
- Permissões `project.site.write` e `project.survey.write`; engenharia baixa foto do local e conta de luz dos
  projetos vinculados (contrato fica fora; filtro na consulta). Contrato 0.11.0.
- Tela: "Local e unidade consumidora" e "Vistoria" no projeto; documentos do projeto visíveis para a engenharia.

## 2026-11-29 — Release 2 provisório, fatia 3: custos do projeto (ADR 0018)
- Migration 00020: `project_costs` com origem obrigatória e imutável (origem documental exige o número) e estado que
  só avança (estimado → comprometido → pago, ou cancelado); pago e cancelado são definitivos. Gatilho no banco e
  validação na API.
- Permissão `project.cost.write` (proprietário, administrador, financeiro). Custos exigem escopo de empresa.
  Contrato 0.10.0.
- Tela: "Custos" no projeto, com totais por estado e o vendido ao lado. A fixture de testes ganha o financeiro.
- `scripts/demo.ps1 start|stop`: sobe o sistema no próprio computador (http://localhost:4180) com a empresa fictícia
  "Solar Demonstração" (`cmd/seed-demo`); a senha é gerada no computador e fica fora do repositório.

## 2026-11-29 — Release 2 provisório, fatia 2: pendências e protocolo com a distribuidora (ADR 0017)
- Migration 00019: `project_pendings` (responsável, fonte, estado e próxima ação com data obrigatórios enquanto
  aberta; protocolo obrigatório ao aguardar a distribuidora; resolvida/cancelada é definitiva) e `project_facts`
  (fato externo com fonte e protocolo, só inclusão, um por tipo). As regras estão em CHECKs no banco e na API.
- Permissões `project.pending.read`, `project.pending.write` e `project.fact.record`. Contrato 0.9.0.
- Tela: "Pendências e protocolos" no projeto, registro da aprovação da distribuidora e "Pendências atrasadas" em
  Projetos, no alcance de cada pessoa (a engenharia vê só as dos projetos em que está vinculada).

## 2026-11-28 — Release 2 provisório, fatia 1: vínculo ao projeto (ADR 0016)
- Migration 00018 (`project_members`) e permissão `project.member.manage` (proprietário, administrador, gestor
  comercial). Engenharia, coordenação e técnico (escopo de projeto) passam a ver os projetos em que estão
  vinculados, sem valores; o comercial continua fechado para eles. Contrato 0.8.0.
- Tela: "Equipe do projeto" para vincular e desvincular; menu Projetos para a engenharia; itens sem preço no
  acesso técnico. Seed do E2E ganha "Eva Engenharia".

## 2026-11-28 — Tempo real do comercial (ADR 0015)
- `opportunity.changed` no outbox junto com cada evento da timeline e cada atividade; o SSE entrega ao vendedor só
  os avisos das oportunidades dele (responsável gravado no payload interno, que não sai para o navegador).
- A tela da oportunidade, as listas, as tarefas, os documentos e as pendências se atualizam sozinhos.

## 2026-11-28 — Limpeza de documentos abandonados
- Migration 00017 e job periódico no worker: intenções de envio vencidas viram `expired`; envios não concluídos há
  mais de 1 dia viram `rejected` (`not_completed`), com o arquivo apagado e o registro no histórico. A função
  percorre as empresas sem desligar o RLS e recusa cortes curtos demais.

## 2026-11-28 — Timeline automática (ADR 0014, provisório)
- Migration 00016: eventos da oportunidade gravados na mesma transação da ação (etapa, responsável, proposta criada,
  enviada e aceita, projeto, documento enviado/verificado/recusado, tarefa criada/concluída).
- `GET /api/v1/opportunities/{id}/timeline` junta eventos e atividades. Contrato 0.7.0.
- Tela: painel "Histórico" na oportunidade. Achado pelo teste e corrigido: o aceite não registrava a mudança para
  "Ganha".

## 2026-11-27 — Documentos (ADR 0013, provisório)
- Fluxo da Especificação §9.3 atrás de interfaces: intenção, link de envio de uso único, conclusão com checksum,
  quarentena, verificação no worker (River), download curto e auditado. Armazenamento local e varredura de
  desenvolvimento; produção recusa os dois. S3 e antivírus reais: BLOCKED na escolha do provedor.
- Migration 00015, contrato 0.6.0, painel de documentos na oportunidade e no projeto (mesmos documentos, H20).
- E2E sobe o worker e o armazenamento local; teste do caminho completo nos 4 navegadores.
- Achados e corrigidos: oportunidade mais larga que o celular com o painel de documentos; nome de download genérico no Safari (cabeçalho sem nome ASCII); no Windows,
  `filepath.Base("/")` devolvia uma barra invertida e o nome era aceito.

## 2026-11-27 — Tarefas e painel de pendências (ADR 0012, provisório)
- Migration 00014: tarefas da oportunidade (concluir é definitivo, garantido por gatilho).
- API: tarefas (`/opportunities/{id}/tasks`, concluir) e `GET /api/v1/commercial/exceptions` (próxima ação
  atrasada ou ausente, tarefa atrasada, proposta vencendo/vencida), no alcance de quem pede. Contrato 0.5.0.
- Telas: painel "Pendências comerciais" no Início e tarefas na oportunidade.
- Achado e corrigido: o painel alargava o Início em telas estreitas (grid sem mínimo zero).
- E2E: axe no Firefox roda numa aba nova (o navegador de teste caía ao repetir a análise após navegação no app);
  menu aberto e diálogo ficam com o Chromium.
- PWA: falha intermitente do teste offline explicada pelo trace — o worker buscava a navegação com o cache HTTP e,
  offline, podia abrir o app sem dados em vez da página "Sem conexão". Navegação agora com `cache: 'no-store'`.
- README com capturas de tela (dados sintéticos) geradas por `e2e/readme-shots.spec.ts`.

## 2026-11-27 — Correções da Fase 4
- Firefox: instabilidade do E2E comercial explicada pelo trace (lista dependia de nova busca lenta sob carga);
  atividades e contatos confirmados entram na lista na hora.
- axe no Firefox por padrão (todas as telas, claro e escuro); contorno documentado para a queda do navegador de
  teste com menu aberto.
- Seletor de responsável na oportunidade para quem tem escopo de empresa; rota `GET /api/v1/commercial/owners`
  (só ID e nome, sem e-mail). Contrato 0.4.1.

## 2026-11-27 — Fase 4 provisória: comercial para projeto (ADR 0011)
- Sem o Pacote MVP, por decisão do proprietário: hipóteses H4–H14 registradas no ADR 0011.
- Migrations 00011 (oportunidades, atividades só de inclusão, permissões comerciais), 00012 (contador por empresa,
  propostas, versões e itens com imutabilidade e total conferidos pelo banco) e 00013 (projetos com cópia dos itens).
- API `commercial` (contrato 0.4.0): clientes, contatos, oportunidades, atividades, propostas, versões, envio,
  aceite e projetos. Vendedor vê só o que é dele (filtro no SQL; fora do alcance → 404).
- Telas: Clientes, Oportunidades, Proposta (editor de rascunho, envio, aceite) e Projetos.
- Defeitos achados pelos testes e corrigidos: tabela do rascunho alargava a página no celular (texto `sr-only`
  absoluto escapava da área rolável); tabelas só de leitura roláveis sem acesso por teclado (axe
  `scrollable-region-focusable`); menu principal agora rola sozinho em telas estreitas.

## 2026-11-27 — Ícones com o logo provisório do proprietário
- Logo enviado (sol, painel e anel) com o fundo quadriculado removido (`scripts/limpar-logo.py`) em
  `apps/web/design/logo-provisorio.png`; favicon 32, ícones 192/512, maskable 512 e apple-touch 180 regerados.
  `favicon.svg` removido; página offline usa o ícone novo.

## 2026-11-27 — Pendências antes da Fase 4: PWA, ESLint, axe, CSP
- PWA online-first: service worker próprio só com arquivos públicos do build, `/api` fora do worker, página offline
  estática; manifesto e ícones (192, 512, maskable, apple-touch). ADR 0010.
- ESLint 10 com regras de tipos (`npm run lint`, zero avisos) e passo no CI.
- CSP sem `unsafe-inline` e cabeçalhos de segurança no build servido; E2E falha em qualquer violação.
- E2E: tempo real nos quatro navegadores (uma Rita por projeto no seed), checagem de origem e de CSP por contexto
  (abas extras e worker), Cache Storage só com arquivos públicos, axe nas telas, medição de LCP/CLS/peso.
- Correções achadas: no WebKit a aba revogada não saía da empresa → evento `session.changed` antes do fim do stream
  (contrato 0.3.1); nome acessível do botão do menu da conta (WCAG 2.5.3); menu não modal (sem `aria-hidden` com
  foco). `npm run e2e` roda o WebKit numa passada separada.
- `docs/legal/inventario-de-dados.md`: insumo para a política de privacidade (não é a política).

## 2026-11-27 — River, outbox e tempo real (SSE)
- Migrations 00008 (`seq` + NOTIFY sem conteúdo no outbox; `auth_purge_sessions`) e 00009 (schema `river`).
- `cmd/migrate river-up`, `cmd/worker` (River como `solar_app`) e job periódico de limpeza de sessões.
- `GET /api/v1/events` (SSE) com hub LISTEN, revalidação da sessão, filtro por permissão e encerramento no shutdown.
- Revogar membro emite `tenant.member.revoked`; frontend atualiza a lista e tira a empresa de quem foi revogado.
- Correções achadas pelo E2E: diálogo de confirmação fechava antes de confirmar (revogação pela tela não ocorria);
  lista de empresas vinha do cache depois da revogação. ADR 0009.

## 2026-11-27 — Fase 3: fundação do frontend
- `apps/web`: Vue 3, Vite, TS 5.9.3, Pinia, TanStack Query, Tailwind v4, Reka UI, cliente tipado do contrato.
- Telas: entrada, escolha de empresa, layout, início, membros, 404. Tokens com contraste AA testado.
- Vitest (48) e Playwright E2E em Chromium, Firefox, WebKit e celular (32) sobre build de produção em HTTPS local.
- Backend: limites de login configuráveis, `cmd/seed-e2e`; `dev-db.ps1 start` sem travar. ADR 0008.

## 2026-11-26 — Fase 2: fundação do backend
- Contrato OpenAPI 3.1.1 (`contracts/openapi/v1/openapi.yaml`): health, login, sessão, logout, empresas, membros.
- Tipos gerados com oapi-codegen v2.8.2; validação de respostas reais e paridade de rotas nos testes (ADR 0006).
- `cmd/api` (Chi, config por ambiente, slog JSON, timeouts, shutdown gracioso), `cmd/bootstrap` (empresa sintética).
- Sessão por cookie `__Host-session`, CSRF em três camadas, Argon2id, limite de tentativas, anti-enumeração (ADR 0007).
- Autorização negando por padrão com auditoria de negação; revogação de membros.
- Migration 00007 `security_events`.

## 2026-11-26 — Fase 1: fundação de dados do Release 0
- Repositório inicial (layout da Especificação Técnica §3.2), módulo Go `integradoras/api`, toolchain Go 1.27.4.
- Migrations 00001–00005: identidade, tenancy, sessões, RBAC + seeds, auditoria append-only, outbox, clientes provisórios.
- RLS com papéis separados e contexto por transação; funções SECURITY DEFINER de login/sessão.
- SQLC (pgx/v5) e `database.InTenantTx`; `cmd/migrate`.
- Testes de integração de isolamento A/B, sessão, pool, auditoria e RBAC contra PostgreSQL 18.7.
- ADRs 0001–0005, ERD, matriz RBAC, runbook, CI (não executado).
- Migration 00006: sessão só entrega tenant com membership e tenant ativos (achado da revisão final), com testes.
- Testes divididos por assunto (isolamento, autenticação, RBAC/auditoria).
