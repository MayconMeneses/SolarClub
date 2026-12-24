# ADR 0048 — Proposta para imprimir ou salvar em PDF

Situação: provisório, feito em 2026-12-23, escolha do dono.

## Decisão
- A página da proposta tem uma folha que só aparece na impressão: empresa, código, versão e data de envio, cliente,
  validade, itens, total e as observações da versão. Nada além do que a versão registrou.
- Usa a impressão do navegador (`window.print`), que também salva em PDF. Sem biblioteca nova e sem arquivo no servidor.
- Só versão enviada ou aceita. Rascunho não vai para o papel, porque ainda pode mudar.
- O tema escuro vale só na tela: o papel sai sempre claro, em qualquer página.

## Limites
- Sem logotipo, CNPJ nem endereço da empresa: o sistema não guarda esses dados.
- Cabeçalho e rodapé do navegador (endereço e data) são opção de quem imprime.
