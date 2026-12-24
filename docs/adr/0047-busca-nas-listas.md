# ADR 0047 — Busca em Clientes, Oportunidades e Projetos

Situação: provisório, feito em 2026-12-23, escolha do dono. Migration 00039.

## Contexto
As três listas são paginadas de 50 em 50 e só tinham "Carregar mais". Achar um cliente antigo dependia de rolar a lista.

## Decisão
- Parâmetro `search` (até 100 caracteres) nas três rotas, no servidor. Cliente: nome ou contato. Oportunidade: título ou
  cliente. Projeto: código, nome ou cliente. O filtro soma-se ao alcance de cada perfil; nada novo fica visível.
- Sem diferenciar maiúscula nem acento, por `search_fold`. `%` e `_` são texto comum (`position`, e não `LIKE`).
- A tela espera 300 ms sem digitação. O texto não vai para o endereço da página nem fica guardado no navegador.
- A lista de projetos passa a trazer `installation_status` (instalação mais recente) e a de oportunidades,
  `next_action_overdue`, calculado no fuso da empresa com a mesma regra do painel de pendências. Contrato 0.31.0.

## Alternativas descartadas
- Filtrar no navegador: só acharia o que já foi carregado.
- Extensão `unaccent`: exige superusuário para instalar.

## Limites
- Sem índice próprio: a busca lê as linhas da empresa. Suficiente para o volume esperado; medir antes de criar índice.
- Não busca por telefone, e-mail nem documento.
