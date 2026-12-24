# ADR 0046 — A equipe de campo envia e vê só a foto do local

Situação: provisório, feito em 2026-12-23, escolha do dono. Migration 00038.

## Contexto
O checklist pode exigir foto do local. O técnico interno e o coordenador de instalação respondem checklists, mas não tinham
acesso a documentos: a tela mandava "Envie a foto em Documentos" e a área não aparecia. O checklist não podia ser concluído
por quem estava em campo. Além disso, abrir o projeto pedia os documentos mesmo assim e gravava negação falsa na auditoria.

## Decisão
- Permissão nova `project.site_photo.write`, escopo de projeto, para os dois papéis. Vale só em projeto com vínculo.
- Com ela, a pessoa lista, envia e baixa documentos do tipo foto do local. Conta de luz, contrato e outros não aparecem, não
  baixam (404) e não são aceitos no envio (422). A rota pela oportunidade segue negada.
- A tela só pede documentos a quem tem permissão; a negação falsa deixa de existir.
- Quem acumula vendedor e equipe de campo mantém todos os documentos das próprias vendas e, no projeto vinculado de um colega,
  tem só a foto do local.

## Alternativas descartadas
- Dar `document.file.*` com escopo de projeto: o escopo mais amplo substitui o menor, e quem acumula vendedor e técnico
  perderia os documentos das próprias vendas. Há teste para isso.

## Limites
- Quem tem a permissão vê todas as fotos do local do projeto, não só as que enviou.
- Empresa com papel próprio (não padrão) não recebe a permissão sozinha.
