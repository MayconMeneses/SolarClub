# ADR 0034 — Fotos do chamado e da vistoria sem metadados

Situação: provisório, feito em 2026-12-10 (item aberto do ADR 0033). Sem migration.

## Contexto
Foto de celular costuma trazer o local onde foi tirada (EXIF). A equipe não precisa disso para atender, e guardar à toa
dado de localização do cliente contraria a minimização da LGPD.

## Decisão
- **A tela remove** antes do envio, mexendo só nos blocos do arquivo: sem recomprimir e sem perder qualidade. Do EXIF
  fica só a orientação, senão a foto tirada com o celular em pé apareceria deitada.
- **O servidor confere**, sem confiar na tela: na verificação, foto de chamado com qualquer bloco fora da lista do que
  pode, com dado depois do fim da imagem ou malformada é recusada (`image_metadata`) e o arquivo é apagado.
- **Vale também para a foto da vistoria** ("Foto do local" em JPG ou PNG), enviada pela equipe: o dono decidiu em
  2026-12-10 não guardar a localização, mesmo como prova de presença.
- As duas listas são iguais: `apps/web/src/shared/imageMetadata.ts` e `apps/api/internal/platform/storage/image_metadata.go`.

## Alternativas descartadas
- Redesenhar a imagem no navegador: perde qualidade e alguns navegadores alteram o resultado de propósito.
- Limpar no servidor: o arquivo com a localização chegaria a ser guardado, e tamanho e hash já registrados mudariam.

## Evidência
| Verificação | Resultado |
|---|---|
| Go com banco, 9 pacotes | PASS |
| Vitest (93), typecheck e lint | PASS |
| Fuzz do leitor de imagens (20 s, 183 mil entradas) | PASS |
| Sabotagens: 16 | 15 detectadas (uma só depois de reforçar o teste); 1 não muda o comportamento (a comparação seguinte já cobre) |
| E2E do portal em Chromium, celular, WebKit e Firefox | PASS |
| E2E completo em Chromium e celular | 49 PASS e 3 FAIL por tempo, com a máquina sem memória livre; os 3 passaram repetidos isolados |

## Limites
- Vale para a foto do chamado e a da vistoria. Os outros documentos (conta de luz, contrato, outro) e a foto do local
  em PDF continuam como chegam.
- O que aparece na própria imagem (placa, fachada) não é tratado.
- Fotos enviadas antes desta mudança não são revistas (só havia dados fictícios).
