# ADR 0049 — Telefone, e-mail e endereço viram links

Situação: provisório, feito em 2026-12-23, escolha do dono.

## Contexto
A aplicação autenticada não tinha link para outros sites, e um teste cobra isso. Quem está em campo copiava telefone e
endereço à mão.

## Decisão
- Telefone abre a ligação (`tel:`), e-mail abre o programa de e-mail (`mailto:`), e o endereço do local abre o Google Maps
  em outra aba, sem informar de onde a pessoa veio (`noopener noreferrer`).
- O endereço só sai do sistema quando a pessoa toca nele. Nome do cliente e código do projeto não vão junto.
- O teste de links aceita só esses três formatos; qualquer outro destino externo continua reprovando.

## Alternativas descartadas
- `geo:`, sem site definido: não abre no computador nem no iPhone.
- Mapa dentro da tela: carregaria conteúdo de terceiro em toda visita ao projeto.

## Limites
- Ao abrir o mapa, o Google recebe o endereço do local.
