# ADR 0037 — PDF enviado fica como chega

Situação: decidido pelo dono em 2026-12-14 (limite aberto do ADR 0036). Sem mudança de código.

## Contexto
Os ADRs 0034 e 0036 tiram a localização das fotos. O PDF pode trazer outros dados internos (autor, programa que gerou,
datas), e ficou a pergunta se também deveriam sair.

## Decisão
O PDF é guardado exatamente como chega, sem limpeza na tela nem recusa no servidor.

## Motivos
- **Assinatura digital:** contrato e outros documentos chegam assinados (gov.br, ICP-Brasil, plataformas de
  assinatura). Remover qualquer dado reescreve o arquivo e anula a assinatura; o documento guardado deixaria de ser o
  assinado. Integridade do dado vem antes.
- **Valor de prova:** o arquivo guardado precisa ser idêntico ao recebido (o hash é conferido na verificação).
- **Não há como o servidor conferir:** quase todo PDF real traz o programa que o gerou, muitas vezes em partes
  compactadas; recusar esses dados seria recusar praticamente todo PDF.
- **Ganho pequeno:** autor e programa são bem menos sensíveis que a localização da foto; o dado pessoal relevante de
  uma conta de luz está no próprio conteúdo, que a equipe precisa ler.

## Alternativa descartada
Limpar na tela só o PDF sem assinatura, com biblioteca nova: reescreve o arquivo inteiro (pode alterar o conteúdo),
aumenta dependências e superfície de leitura, e o servidor não teria como conferir.

## Consequência
Nenhum código muda. Se surgir um caso concreto (por exemplo, PDF gerado pela própria empresa com dado pessoal no
autor), a limpeza deve ocorrer na origem, ao gerar o arquivo.
