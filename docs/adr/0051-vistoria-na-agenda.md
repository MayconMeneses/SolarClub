# ADR 0051 — Vistoria na agenda de campo

- **Data:** 2026-12-24
- **Status:** Aceita como **provisória** (completa os ADRs 0019 e 0045)

## Contexto
A agenda juntava instalação e visita de pós-venda, mas a vistoria só aparecia dentro do projeto (limite do ADR 0045). A
mesma pessoa podia ter vistoria e instalação no mesmo dia sem ninguém perceber.

## Decisão
- `GET /agenda` traz `surveys`: as vistorias **agendadas** do período, com o mesmo alcance das instalações
  (`project.record.read`). Contrato 0.33.0. Sem migration.
- **A tela não inventa horário:** a vistoria só tem dia. Ela aparece por último no dia, como "Horário a combinar".
- **Aviso próprio:** com vistoria no meio, a tela diz "Mesmo dia em outro projeto, confirme o horário", e não "Mesmo
  horário". Quando o conflito já é certo por outro compromisso, só esse aviso aparece.
- A linha abre o projeto já na vistoria. O Início usa a mesma lista.

## Limites
- Vistoria agendada com data passada sai da agenda e continua no projeto, como os outros compromissos.
- O formulário de agendamento não avisa antes de salvar.
- Até 200 vistorias por consulta.

## Evidência
Ver `docs/CHANGELOG.md`, 2026-12-24.
