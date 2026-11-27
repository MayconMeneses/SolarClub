# ADR 0007 — Sessão, CSRF e controles compensatórios do login sem MFA

- **Data:** 2026-11-26
- **Status:** Aceita
- **Base:** ADR-008, ADR-020, Especificação Técnica §5.5, §6, §12.1, §13.4.

## Decisão
**Sessão**
- Token opaco de 32 bytes aleatórios (base64url) no cookie `__Host-session`: `Secure` sempre (não existe
  opção para desligar), `HttpOnly`, `SameSite=Lax`, `Path=/`, sem `Domain`. O banco guarda só o SHA-256.
- Login sempre cria sessão nova (contra fixação). Troca de empresa gira o token na mesma sessão.
- Inatividade de 30 min e prazo absoluto de 12 h (configuráveis, absoluto ≤ 7 dias). Renovação a cada
  requisição, no máximo uma escrita por minuto e limitada ao prazo absoluto (`LEAST`).
- Logout revoga no servidor antes de responder. Membro suspenso/revogado perde a empresa na sessão (00006).

**Autorização na sessão**
- Permissões são avaliadas a cada requisição (membership ativo → atribuições → concessões). Mudança de papel vale
  na próxima requisição da mesma sessão; sessões não são revogadas por troca de papel (Especificação §6.1, "conforme
  política"). Membership suspenso/revogado tira a empresa da sessão (00006).
- Escopo efetivo = o mais restrito entre o escopo da concessão e o da atribuição.

**CSRF** (três camadas)
1. Métodos que alteram estado exigem `Origin` igual a `PUBLIC_ORIGIN` e, se presente, `Sec-Fetch-Site: same-origin`
   — inclusive no login.
2. Token CSRF = HMAC-SHA256(segredo, hash do token de sessão), enviado em `X-CSRF-Token`; muda com a rotação.
3. Corpo só `application/json` (415 caso contrário); `SameSite=Lax` no cookie.

**Senha e login**
- Argon2id m=19 MiB, t=2, p=1 (OWASP), string PHC, comparação em tempo constante, parâmetros do hash com teto
  (hash adulterado não força custo absurdo), semáforo de concorrência (padrão 4).
- Política: 15 a 128 caracteres; passphrases e gerenciadores de senha permitidos.
- Mesma resposta 401 para e-mail inexistente, senha errada e conta inativa, sempre com uma verificação Argon2id
  (fictícia quando não há hash) para o tempo não revelar a conta.
- Limite de tentativas em memória por IP (30 / 5 min) e por e-mail (10 / 15 min) → 429 com `Retry-After`.
- Eventos em `security_events` (00007): sucesso, falha (com código do motivo), bloqueio, logout, troca de empresa.
  Sem e-mail, IP, senha, token ou cookie.

## Riscos residuais e pendências (classificação da skill `security`)
- POTENTIAL RISK — bloqueio de conta por terceiros: o limite por e-mail conta qualquer tentativa; quem conhece o
  e-mail pode impedir o login do dono por até 15 min a cada 10 tentativas. Mitigar depois com limite só de falhas
  e desafio adicional, quando houver infraestrutura.
- Sobrecarga do hasher até o prazo da requisição responde 503 `busy` (não 401), para não registrar senha errada falsa.
- **Verificação de senhas vazadas** (§5.5): depende de serviço externo, adiado com os provedores. Pendente.
- **Recuperação de senha por token de uso único**: depende de provedor de e-mail. Pendente; rota fora do contrato.
- **Alertas de eventos relevantes ao usuário**: idem.
- Rate limit vale por processo: com várias réplicas o limite se multiplica. Trocar por armazenamento
  compartilhado (PostgreSQL) quando houver hospedagem com mais de uma réplica.
- IP do cliente vem de `RemoteAddr`; atrás de proxy será preciso configurar proxy confiável explicitamente.
- Sem MFA no login (ADR-020): senha continua sendo fator único; os controles acima reduzem, não eliminam, o risco.
