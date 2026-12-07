# ADR 0031 — Portal do cliente: convite por link, publicação explícita e barreira por sessão

- Situação: aceito (provisório, P1 pós-MVP)
- Data: 2026-12-07
- Decisão do dono: começar o portal do cliente; o primeiro acesso é por link de convite copiado pela equipe, porque
  ainda não há provedor de e-mail.

## Contexto
A Especificação Técnica (§5.4 e regra 9 de §10.3) diz que o cliente final acessa só a própria instalação e os
documentos publicados explicitamente para ele, com permissões próprias, diferentes das do prestador. O papel
`customer` existe desde a 00004, sem nenhuma permissão. O sistema não cria usuário pela aplicação: só o comando
`bootstrap`. A RLS isola empresas; dentro da empresa, quem decide é a permissão conferida em cada rota.

## Decisão
- **Conta de cliente.** Uma conta de portal é um membership ativo, com o papel `customer`, ligado a exatamente um
  cliente (`customer_portal_accounts`, chave composta com a empresa). Só o resgate de convite cria essa ligação.
- **Convite.** A equipe (permissão `customer.portal.invite`: proprietário e administrador) gera um link de uso
  único para um cliente:
  - o token tem 32 bytes aleatórios e vai no fragmento da URL (`/convite#…`), que o navegador não envia ao servidor
    nem em `Referer`;
  - no banco fica só o hash (SHA-256), com prazo de 72 h, e o convite pode ser revogado;
  - emissão, revogação e resgate são auditados, e o resgate tem limite por IP;
  - no resgate, a pessoa informa nome, e-mail e senha (mesma política de senha do login). O e-mail não pode ser de
    conta existente: ligar conta existente exigiria provar a senha dela e fica para depois. Depois do resgate, a
    pessoa entra pelo login normal;
  - qualquer token ruim (inexistente, vencido, usado ou revogado) recebe a mesma resposta.
- **Barreira por sessão.** A resolução da sessão (`auth_resolve_session`) passa a dizer se o membership da empresa
  ativa é conta de portal. Uma camada na frente das rotas da equipe recusa conta de portal com 403
  (`portal_account`), antes de qualquer handler. As rotas do portal fazem o contrário: só conta de portal entra.
  Ficam abertas às duas: sessão, saída e empresas. Assim, uma rota nova da equipe já nasce fechada para o cliente,
  sem depender de cada handler conferir permissão.
- **Rotas do portal** (permissão `customer.portal.read`, escopo `self`): dados do cliente, projetos com a situação
  da instalação, documentos publicados e o link de download. Todas filtram pelo cliente da conta, lido de novo no
  banco a cada requisição. Valores, custos, propostas, equipe e pendências ficam fora.
- **Publicação explícita.** Publicar é gravar o documento em `document_customer_publications` (quem e quando).
  Só documento verificado pode ser publicado (gatilho no banco). Publicar e retirar exigem `document.customer.publish`
  (proprietário e administrador) e são auditados. Nada é publicado por padrão.
- **Download do portal.** O link assinado tem propósito próprio (`customer_download`). Ao baixar, o servidor confere de
  novo a conta de portal, o cliente e a publicação. Retirar a publicação corta o download na hora, mesmo com link
  ainda válido.

## Consequências
- `customer_portal_invites` e `customer_portal_accounts` usam RLS sem `FORCE`, como as tabelas de identidade da 00001:
  `portal_find_invite` e `auth_resolve_session` (SECURITY DEFINER) precisam lê-las antes de existir contexto de
  empresa. O papel da aplicação continua sujeito à RLS. O teste de RLS por tabela lista as duas como exceção, com motivo.
- A publicação fica numa tabela própria (`document_customer_publications`), porque documento verificado é final no
  banco (`documents_guard`) e não deve mudar. Um gatilho só aceita documento verificado.
- Entram duas superfícies públicas novas para o pentest: o resgate de convite e a criação de senha por ele.
  "Recuperação de senha" continua não existindo.
- Revogar a conta do cliente usa o fluxo de membros que já existe (`/members/{id}/revoke`).
- Exportação (ADR 0028), decidida pelo dono em 2026-12-07: o ZIP de dados essenciais leva `portal_convites.csv`,
  `portal_contas.csv` e `documentos_publicados.csv`. O hash do token do convite fica de fora, como as senhas.
- Ficam para depois: ligar conta existente, mais de um cliente por conta, notificações, chamados abertos pelo
  cliente e acompanhamento detalhado da obra.

## Alternativas descartadas
- **Conferir permissão só em cada handler, sem barreira.** Uma rota nova esquecida exporia a empresa inteira ao cliente.
- **RLS por cliente em todas as tabelas.** Seria a defesa mais forte, mas mexeria em dezenas de políticas e
  consultas. A barreira por sessão cobre todas as rotas, e um teste prova isso.
- **Esperar o provedor de e-mail.** O dono preferiu o link de convite.
