# Inventário de dados pessoais — insumo para a política de privacidade

**Isto não é a política de privacidade.** É o levantamento técnico do que o sistema coleta hoje (código em
2026-11-27, Release 0), para o proprietário e a revisão jurídica redigirem a política e os termos (itens 1 e 2 do
checklist). Papel controlador/operador e bases legais: **decisão do proprietário** (Especificação Técnica §12.3).
Atualizar a cada módulo novo.

| Dado | Onde | Para quê | Retenção hoje | Fonte no código |
|---|---|---|---|---|
| E-mail (normalizado) | `users.email_normalized` | Identificar a pessoa na entrada | Enquanto o usuário existir (sem exclusão implementada) | migration 00001 |
| Nome de exibição | `users.display_name` | Mostrar quem está usando e na lista de membros | Idem | 00001 |
| Senha | `users.password_hash` (Argon2id, nunca a senha) | Verificar a entrada | Idem | 00001, `authn/password.go` |
| Vínculo com empresas e papéis | `tenant_memberships`, `role_assignments` | Autorização | Idem (revogação mantém o registro) | 00001, 00002 |
| Sessão | `auth_sessions` (hash do token, datas de criação/último uso/expiração, empresa ativa) | Manter a pessoa conectada | Apagada 30 dias após expirar ou ser revogada (job `sessions.purge_expired`) | 00001, 00008, ADR 0009 |
| Cookie `__Host-session` | Navegador | Sessão (estritamente necessário; HttpOnly, Secure) | Até sair ou expirar (inatividade/limite absoluto) | ADR 0007 |
| Eventos de segurança | `security_events` (tipo, resultado, IDs de usuário/sessão, motivo; **sem** e-mail, IP, senha ou token) | Detectar abuso | Sem rotina de retenção ainda | 00007 |
| Trilha de auditoria | `audit_events` (quem, ação, recurso, resultado; metadados mínimos sem dado pessoal) | Responsabilização dentro da empresa | Append-only; sem rotina de retenção ainda | 00003 |
| Endereço IP | **Só em memória** (limite de tentativas de entrada) | Bloquear força bruta | Some ao reiniciar a API; não é gravado em banco nem em log | `identity/auth.go` |
| Clientes e contatos (provisório) | `customers`, `contacts` (nome, e-mail, telefone opcionais) | Tabela provisória, sem tela | Idem | 00005, ADR 0005 |

**Não coletado:** analytics, cookies de terceiros, rastreadores, localização, dados no armazenamento do navegador
(o E2E confere: só o cookie de sessão e, no Cache Storage, arquivos públicos do build).

**Pontos para a política e os termos decidirem:** controlador/operador por empresa cliente; prazo de retenção de
usuários, auditoria e eventos de segurança; canal do titular (acesso, correção, exclusão); suboperadores (hospedagem,
e-mail — adiados).
