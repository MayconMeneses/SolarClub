# ADR 0036 — Toda foto enviada pela equipe sem a localização

Situação: provisório, feito em 2026-12-14 (limite aberto do ADR 0034). Sem migration.

## Contexto
O ADR 0034 tirou a localização (EXIF e afins) da foto do chamado e da foto da vistoria. Os outros documentos
(conta de luz, contrato, outro) enviados como foto de celular continuavam guardados com o local onde foram tirados.
A equipe não precisa disso, e guardar à toa dado de localização contraria a minimização da LGPD.

## Decisão
- A regra do ADR 0034 vale para **toda imagem JPG ou PNG**, de qualquer tipo de documento: a tela remove antes do
  envio e o servidor confere na verificação; foto com metadados é recusada (`image_metadata`) e o arquivo apagado.
- PDF continua como chega.

## Alternativas descartadas
- Manter só para fotos "do local": a conta de luz fotografada em casa traz o endereço do cliente com coordenadas.
- Limpar no servidor: mesmos motivos do ADR 0034 (o arquivo chegaria a ser guardado; tamanho e hash mudariam).

## Evidência
Ver o CHANGELOG de 2026-12-14.

## Limites
- Metadados de PDF (autor, programa) não são tratados.
- Documentos verificados antes desta mudança não são revistos (só havia dados fictícios).
