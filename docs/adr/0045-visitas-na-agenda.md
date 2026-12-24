# ADR 0045 — Visitas de pós-venda na agenda de campo

- **Data:** 2026-12-24
- **Status:** Aceita como **provisória** (completa os ADRs 0023 e 0027)

## Contexto
A agenda mostrava só os dias de instalação. A visita de pós-venda aparecia apenas dentro do chamado, então a mesma
pessoa podia ser marcada em dois lugares sem ninguém perceber. O dono escolheu juntar as duas coisas na agenda.

## Decisão
- **Mesma rota:** `GET /agenda` passa a trazer `work_orders` (ordens agendadas ou em execução) ao lado de `items`, e a
  equipe de cada instalação em `team`. Contrato 0.30.0. Sem migration.
- **Cada lista segue a própria permissão:** as instalações continuam com `project.record.read`; as visitas usam
  `ticket.record.read` e o alcance dela, que pode ser menor. Sem essa permissão (vendedor, financeiro, engenharia,
  gerente comercial) a lista vem vazia, sem erro, e as instalações continuam.
- **Tela:** uma lista só por dia, na ordem dia inteiro, manhã, tarde. Cada linha diz em texto se é instalação ou visita
  de pós-venda, a situação e as pessoas. Há filtro por pessoa. O Início usa a mesma lista.
- **Aviso de horário:** a linha avisa quando a mesma pessoa está em outro projeto no mesmo horário (dia inteiro choca
  com qualquer período). É aviso, não bloqueio. No mesmo projeto não avisa: a pessoa já está no local.

## Limites
- O aviso considera só o que quem está vendo pode ver, e só na agenda. A tela nunca afirma que não há conflito.
- Vistoria (ADR 0019) não entra na agenda nem no aviso. Resolvido no ADR 0051.
- O formulário de agendamento não avisa antes de salvar.
- Visita aberta com data passada sai da agenda e continua no chamado, como já acontecia com o dia de instalação.
- Até 200 linhas de cada tipo por consulta.

## Evidência
Ver `docs/CHANGELOG.md`, 2026-12-24.
