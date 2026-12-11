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
| Clientes | `customers` (tipo pessoa/empresa, nome, responsável) | Cadastro comercial (Fase 4 provisória) | Sem exclusão implementada | 00005, ADR 0011 |
| Contatos do cliente | `contacts` (nome; e-mail e telefone opcionais) | Falar com o cliente | Sem exclusão implementada | 00005, ADR 0011 |
| Oportunidades e atividades | `opportunities`, `opportunity_activities` (texto livre: pode conter dado pessoal digitado) | Acompanhar a venda | Atividades só de inclusão (não se apagam pela aplicação) | 00011 |
| Tarefas | `opportunity_tasks` (título em texto livre, prazo, responsável) | Organizar o acompanhamento da venda | Sem exclusão pela aplicação; concluída não muda | 00014 |
| Documentos (arquivos) | Armazenamento de objetos + `documents` (nome do arquivo, tipo, tamanho, hash) | Conta de luz, fotos do local, contrato: tipicamente com **nome, endereço e às vezes CPF** | Sem exclusão implementada; recusados têm o arquivo apagado | 00015, ADR 0013 |
| Eventos da timeline | `opportunity_events` (tipo, autor, nome do novo responsável, nome do arquivo, título da tarefa) | Histórico da venda | Só inclusão; sem exclusão pela aplicação | 00016, ADR 0014 |
| Propostas e projetos | `proposals`, `proposal_versions`, `proposal_lines`, `projects`, `project_items` (itens e valores; observações em texto livre) | Proposta comercial e projeto vendido | Versão enviada e projeto imutáveis pela aplicação | 00012, 00013 |
| Pendências e fatos do projeto | `project_pendings`, `project_facts` (título, próxima ação e observação em texto livre; número de protocolo da distribuidora; responsável) | Acompanhar protocolos e pendências do projeto | Sem exclusão pela aplicação (cancelar é um estado); fato só de inclusão | 00019, ADR 0017 |
| Custos do projeto | `project_costs` (descrição em texto livre, valor, número da nota ou do recibo) | Acompanhar o custo do projeto | Sem exclusão pela aplicação; pago e cancelado não mudam | 00020, ADR 0018 |
| Local e unidade consumidora | `customer_sites` (endereço da instalação, número da UC ligado ao titular, distribuidora, consumo médio), `project_sites` | Dimensionar e acompanhar a instalação | Sem exclusão pela aplicação | 00021, ADR 0019 |
| Modelos de checklist | `checklist_templates`, `checklist_versions`, `checklist_items` (texto da empresa, sem dado pessoal; autor e data da publicação) | Padronizar conferências da empresa | Sem exclusão; versão publicada não muda | 00023, ADR 0021 |
| Checklists do projeto | `project_checklists`, `checklist_responses` (respostas em texto livre, quem respondeu e quando, foto ligada) | Registrar conferências e evidências do projeto | Sem exclusão; concluído não muda | 00024, ADR 0022 |
| Equipamentos | `serialized_assets` (tipo, fabricante, modelo, número de série, motivos de troca/anulação), `asset_events` (quem fez e quando) | Rastrear equipamentos instalados e trocas | Sem exclusão; histórico só de inclusão | 00027, ADR 0024 |
| Fotos do chamado (portal) | Armazenamento de objetos + `documents` (tipo `ticket_photo`) | Mostrar o problema à equipe; a localização dos metadados é removida antes do envio (ADR 0034) | Sem exclusão implementada; recusadas têm o arquivo apagado | 00033, ADR 0033 |
| Chamados de pós-venda | `service_tickets` (título, descrição do problema, canal de recebimento, prioridade, próxima ação, resolução), `ticket_events` (quem fez, quando, observações) | Atender o cliente depois da instalação | Sem exclusão; trilha só de inclusão. Não guarda contato do cliente nem dado de garantia | 00028, ADR 0026 |
| Ordens de serviço | `work_orders` (técnico, data e período da visita, serviço, resultado ou motivo do cancelamento) | Agendar e registrar a visita de pós-venda | Sem exclusão; concluída e cancelada não mudam | 00029, ADR 0027 |
| Instalação e agenda | `installations` (estados, motivos de bloqueio, cancelamento e exceção, quem concluiu), `installation_assignments` (quem está na equipe), `installation_visits` (dias de campo e observação livre) | Conduzir a instalação e a agenda da equipe | Sem exclusão; concluída e cancelada não mudam | 00026, ADR 0023 |
| Vistorias | `site_surveys` (data, responsável, telhado, área, sombreamento e resultado em texto livre) | Registrar a vistoria técnica | Sem exclusão; realizada e cancelada não mudam | 00021, ADR 0019 |

**Exportação (ADR 0028):** proprietário e administrador baixam um ZIP com os dados acima (membros com nome e e-mail;
documentos só com metadados) e, em outro ZIP, a auditoria. Nada fica guardado no servidor nem no navegador; cada
exportação é auditada. Senhas, sessões e eventos de segurança não vão. Serve ao pedido de portabilidade da empresa
cliente; o atendimento ao titular pessoa física continua pendente (abaixo).

**Não coletado:** analytics, cookies de terceiros, rastreadores, localização, dados no armazenamento do navegador
(o E2E confere: só o cookie de sessão e, no Cache Storage, arquivos públicos do build).

**Atenção (Fase 4):** atividades e observações são texto livre e imutáveis pela aplicação; se alguém digitar dado
pessoal ali, hoje não há como apagar sem intervenção no banco. Decidir retenção e direito de exclusão antes de uso real.

**Pontos para a política e os termos decidirem:** controlador/operador por empresa cliente; prazo de retenção de
usuários, auditoria e eventos de segurança; canal do titular (acesso, correção, exclusão); suboperadores (hospedagem,
e-mail — adiados).
