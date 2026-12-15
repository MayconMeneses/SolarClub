# ADR 0038 — Limite de tentativas por convite do portal

Situação: provisório, feito em 2026-12-14, achado da revisão de segurança do portal. Sem migration.

## Contexto
O resgate do convite responde "Este e-mail já tem conta" (409 `email_taken`) para não consumir o convite à toa. Os
usuários são da plataforma, não de uma empresa: com um único link válido, quem o tivesse poderia testar e-mails à
vontade e descobrir quem tem conta em qualquer integradora, inclusive funcionários de outras. O único freio era o
limite por IP (30 a cada 5 minutos), que se contorna trocando de rede.

## Decisão
- Além do limite por IP, **5 tentativas por convite a cada hora**. A sexta recebe 429 com `Retry-After` e gera
  evento de segurança `portal.invite.rate_limited`, mesmo com e-mail novo.
- A mensagem "já tem conta" continua: quem recebe o convite precisa saber que deve usar outro e-mail.

## Alternativas descartadas
- Mensagem genérica para qualquer erro: o cliente não saberia por que não consegue entrar.
- Consumir o convite no primeiro erro: um engano de digitação obrigaria a pedir outro convite.

## Limites
- O limite fica na memória de cada processo da API (como os de login): com várias instâncias, multiplica.
- Até 5 e-mails por hora por convite ainda podem ser testados; a equipe vê os eventos de segurança.
