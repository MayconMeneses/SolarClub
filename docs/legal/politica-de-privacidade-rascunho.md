# Política de Privacidade — RASCUNHO PARA REVISÃO JURÍDICA

> **Não publicar sem revisão de advogado.** Rascunho técnico escrito a partir de `inventario-de-dados.md` (o que o
> sistema coleta de fato em 2026-12-01). Os campos entre colchetes, como `[RAZÃO SOCIAL]`, precisam ser preenchidos
> pelo proprietário. Os trechos marcados **(DECIDIR)** dependem de decisão do proprietário ou do jurídico
> (Especificação Técnica §12.3).

Última atualização: [DATA]

## 1. Quem somos e a quem esta política se aplica
Esta política explica como a plataforma **[NOME DO PRODUTO]**, mantida por **[RAZÃO SOCIAL]**, inscrita no CNPJ
**[CNPJ]**, com sede em **[ENDEREÇO]**, trata dados pessoais. Ela segue a Lei Geral de Proteção de Dados
(Lei nº 13.709/2018, LGPD).

A plataforma é um sistema de gestão para empresas integradoras de energia solar (as "empresas clientes"). Há dois
papéis diferentes:

- **Dados da conta de quem usa a plataforma** (e-mail, nome, senha, sessões e registros de segurança): nesses dados,
  **[RAZÃO SOCIAL] é controladora**. **(DECIDIR)**
- **Dados que a empresa cliente cadastra sobre os clientes dela** (clientes finais, contatos, endereços de instalação,
  unidades consumidoras, documentos, propostas, projetos): nesses dados, **a empresa cliente é a controladora** e
  **[RAZÃO SOCIAL] atua como operadora**, tratando os dados só para prestar o serviço e conforme as instruções da
  empresa cliente. **(DECIDIR; formalizar em contrato ou acordo de tratamento de dados com cada empresa cliente)**

## 2. Quais dados tratamos
### 2.1 Dados da conta
- E-mail e nome de exibição.
- Senha: guardamos apenas uma versão protegida (hash Argon2id), nunca a senha em si.
- Empresas a que a pessoa tem acesso e os papéis dela.
- Sessão de acesso: um cookie estritamente necessário (`__Host-session`) e, no servidor, o registro da sessão (datas
  de criação, último uso e expiração).
- Registros de segurança e de auditoria: quem fez qual ação, quando e com que resultado. Esses registros não guardam
  senha, token, e-mail nem endereço IP.
- Endereço IP: usado apenas na memória do servidor, para limitar tentativas de entrada. Não é gravado em banco nem em
  log.

### 2.2 Dados cadastrados pelas empresas clientes (como operadora)
- Clientes e contatos: nome, e-mail e telefone (os dois últimos são opcionais).
- Local da instalação e unidade consumidora: endereço, distribuidora, número da UC e consumo médio.
- Documentos enviados, como conta de luz, fotos do local e contrato, que podem conter nome, endereço e, às vezes, CPF.
- Propostas, projetos, vistorias, checklists, instalação, agenda de campo, equipamentos (fabricante, modelo e número
  de série) e custos.
- Campos de texto livre (atividades, observações, motivos): podem conter dados pessoais digitados pelos usuários.

### 2.3 O que não coletamos
Não usamos ferramentas de análise de navegação, cookies de terceiros, rastreadores nem localização. O navegador não
guarda dados da empresa: só o cookie de sessão e arquivos públicos do próprio aplicativo.

## 3. Para que usamos e com qual base legal **(DECIDIR com o jurídico)**
| Finalidade | Dados | Base legal sugerida (LGPD art. 7º) |
|---|---|---|
| Criar e manter o acesso à conta | Dados da conta | Execução de contrato (inciso V) |
| Segurança, prevenção de fraude e de abuso | Sessão, registros de segurança, IP em memória | Legítimo interesse (inciso IX) e segurança (art. 46) |
| Auditoria dentro da empresa cliente | Trilha de auditoria | Cumprimento de obrigação / legítimo interesse **(DECIDIR)** |
| Prestar o serviço contratado pela empresa cliente | Dados da seção 2.2 | Definida pela empresa cliente (controladora) |

## 4. Com quem compartilhamos
- **Suboperadores de infraestrutura:** hospedagem, armazenamento de arquivos e verificação antivírus, e envio de
  e-mail no futuro. **(DECIDIR: listar os fornecedores escolhidos e os países onde os dados ficam; se houver
  transferência internacional, indicar a base do art. 33)**
- Autoridades, quando houver obrigação legal ou ordem judicial.
- Não vendemos dados pessoais.

## 5. Por quanto tempo guardamos **(DECIDIR prazos)**
- **Sessões:** apagadas 30 dias depois de expirar ou de serem encerradas (já implementado).
- **Conta de usuário:** enquanto a conta existir. Prazo depois do encerramento: **[PRAZO]**.
- **Registros de segurança e auditoria:** **[PRAZO]**. Hoje não há rotina automática de descarte.
- **Dados cadastrados pela empresa cliente:** enquanto durar o contrato com ela. No encerramento: **[PRAZO E FORMA:
  devolução e/ou eliminação]**.

> **Atenção técnica:** hoje a plataforma não tem exclusão automática para vários desses dados. Históricos, atividades
> e registros são, por desenho, só de inclusão. Até existir a rotina, pedidos de eliminação são atendidos
> manualmente pela equipe técnica. Esta política não deve prometer um prazo de atendimento que a operação não
> consiga cumprir.

## 6. Direitos do titular (LGPD art. 18)
Você pode pedir:
- confirmação de que tratamos seus dados e acesso a eles;
- correção;
- anonimização, bloqueio ou eliminação de dados desnecessários;
- portabilidade;
- informação sobre compartilhamento;
- revogação do consentimento, quando o tratamento se basear nele.

- **Dados da conta:** fale com **[E-MAIL DO ENCARREGADO]**.
- **Dados cadastrados por uma empresa cliente (você é cliente de uma integradora):** o pedido deve ser feito à própria
  integradora, que é a controladora. Nós a apoiamos no atendimento.

Atendemos em até **[PRAZO]**. **(DECIDIR; a LGPD prevê 15 dias para a confirmação em formato completo — art. 19, II)**

## 7. Segurança
Usamos medidas técnicas e administrativas para proteger os dados:
- separação entre empresas no banco de dados (cada empresa só enxerga os próprios dados);
- controle de acesso por papel e por projeto;
- senhas protegidas com Argon2id;
- cookie de sessão protegido (HttpOnly, Secure);
- trilha de auditoria;
- documentos verificados antes de ficarem disponíveis;
- links de download temporários.

Nenhum sistema é totalmente imune a incidentes. Em caso de incidente relevante, comunicaremos a ANPD e os titulares
afetados, conforme o art. 48.

## 8. Encarregado (DPO)
**[NOME DO ENCARREGADO]** — **[E-MAIL DO ENCARREGADO]**.

## 9. Mudanças nesta política
Avisaremos as empresas clientes sobre mudanças relevantes antes de elas valerem. A data da última atualização fica no
topo deste documento.
