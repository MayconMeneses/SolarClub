# ADR 0021 — Release 2 provisório, fatia 5a: modelos de checklist versionados

- **Data:** 2026-12-01
- **Status:** Aceita como **provisória** (segue o ADR 0016)

## Contexto
A Especificação Técnica pede checklists versionados com respostas auditáveis (§10.4: `checklist_templates`,
`checklist_versions`, `checklist_items`, `checklist_responses`) e "origem dos requisitos" (§20).

A §12 diz que o software não substitui profissional habilitado, ART/RT, NR-10, NR-35 nem regra de distribuidora:
checklists de segurança são fornecidos e aprovados por responsáveis competentes.

A fatia 5 foi dividida em duas partes, como a 4:
- **5a (este ADR):** modelos, versões e itens.
- **5b:** aplicar ao projeto, respostas, foto como evidência e a exigência na vistoria.

## Decisão
- **Tabelas com os nomes da especificação (migration 00023).**
  - `checklist_templates`: nome único por empresa (sem diferenciar maiúsculas de letras sem acento), arquivável.
  - `checklist_versions`:
    - rascunho → publicada;
    - no máximo um rascunho por modelo (índice parcial);
    - número sequencial.
  - `checklist_items`:
    - texto até 200 caracteres;
    - tipo de resposta `check`, `text` ou `photo`;
    - obrigatório ou não;
    - orientação opcional;
    - até 100 itens por versão.
- **Publicada é imutável, no banco.**
  - O gatilho `checklist_versions_guard` recusa alterar a versão publicada e apagar qualquer versão. Ele também
    recusa publicar sem item.
  - O gatilho `checklist_items_guard` recusa incluir, alterar ou apagar item de versão que não é rascunho.
  - A API responde 409 `version_published` antes de chegar ao banco.
- **Origem dos requisitos obrigatória para publicar.** É um texto livre da empresa: o procedimento, a versão e
  quem aprovou.
  - CHECK no banco e 422 `requirements_source` na API.
  - A tela mostra um aviso fixo: o conteúdo é da empresa, e o sistema não fornece regras técnicas nem de segurança.
- **Nova versão** copia os itens e a origem da última publicada. Já existe rascunho → 409 `draft_exists`.
- **Arquivar** não mexe em versão publicada. Enquanto arquivado, não abre versão nova nem salva ou publica o rascunho
  aberto (409 `template_archived`); na fatia 5b, também não é usado em projetos novos. Reativar é permitido.
- **H35 — Quem escreve modelos:** `checklist.template.manage`, escopo de empresa, para proprietário e
  administrador.
  - O gestor comercial fica de fora: o conteúdo pode ser técnico ou de segurança e precisa de responsável
    competente.
  - Os papéis `installation_coordinator` e `internal_technician` existem (migration 00004). Eles vão usar
    checklists na 5b, sem editar modelos.

## Fica para a fatia 5b
- Aplicar uma versão publicada ao projeto (fixando a versão) e opcionalmente a uma vistoria.
- Responder com autor e data e auditar cada mudança. Checklist concluído é definitivo.
- Item de foto aponta para documento `site_photo` verificado da oportunidade de origem. A verificação vale na
  resposta e de novo na conclusão.
- A vistoria realizada exige que o checklist ligado a ela esteja concluído. Vistoria sem checklist segue como hoje.
- **NOT_RUN:** "exceção autorizada com motivo e auditoria" (invariante 6, §11.3) trata da conclusão da instalação,
  que ainda não existe. Não foi criado estado de instalação para cumprir a regra.

## Evidência
- `TestChecklistTemplatesVersioned` cobre:
  - vendedor, engenharia e financeiro recebem 403;
  - nome repetido → 409;
  - item inválido;
  - publicar sem itens e sem origem → 422;
  - revisão velha → 409;
  - publicada não muda → 409;
  - v2 copia a v1 e editar a v2 não muda a v1;
  - um rascunho por vez;
  - arquivar com versão; arquivado não abre versão nova nem salva ou publica o rascunho (409);
  - outra empresa recebe 404;
  - o banco recusa, como `app_runtime`, alterar ou apagar item e versão publicados, incluir item e publicar sem
    origem.
- Três mutações detectadas:
  - tirar o bloqueio do gatilho de itens;
  - tirar o 409 de versão publicada na API (vira 500 pelo gatilho);
  - tirar a exigência da origem na API (vira 500 pelo CHECK).
- E2E completo: 59 + 20 = 79 aprovados (Chromium, celular e WebKit; depois Firefox). O teste de checklist rodou de novo
  nos 4 navegadores após o último ajuste (4/4):
  - a proprietária cria o modelo, ordena itens, é barrada sem origem, publica com confirmação, vê a versão
    definitiva e cria a v2;
  - o vendedor não vê o menu e recebe "sem permissão";
  - axe nos temas claro e escuro, no Chromium, no celular e no Firefox (o WebKit só roda axe com E2E_AXE_ALL=1).
- Contrato 0.13.0.
