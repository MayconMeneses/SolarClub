import { ApiError, type Installation, type VisitPeriod } from '@/shared/api/client'
import { commercialError } from '@/modules/commercial/errors'

export const statusLabel: Record<Installation['status'], string> = {
  planned: 'Planejada',
  team_confirmed: 'Equipe confirmada',
  material_checked: 'Material conferido',
  in_field: 'Em campo',
  blocked: 'Bloqueada',
  completed: 'Concluída',
  cancelled: 'Cancelada',
}

export const periodLabel: Record<VisitPeriod, string> = { morning: 'Manhã', afternoon: 'Tarde', full_day: 'Dia inteiro' }

/** Próximo passo normal de cada estado (o mesmo caminho que a API aceita). */
export const nextStep: Partial<Record<Installation['status'], { to: Installation['status']; label: string }>> = {
  planned: { to: 'team_confirmed', label: 'Confirmar equipe' },
  team_confirmed: { to: 'material_checked', label: 'Confirmar material conferido' },
  material_checked: { to: 'in_field', label: 'Iniciar em campo' },
  blocked: { to: 'in_field', label: 'Retomar em campo' },
}

const byCode: Record<string, string> = {
  installation_active: 'Este projeto já tem uma instalação em andamento.',
  installation_closed: 'Esta instalação já foi concluída ou cancelada e não muda mais.',
  invalid_transition: 'Esta mudança de estado não é permitida agora.',
  checklist_incomplete: 'Conclua os checklists ligados à instalação antes de concluí-la.',
  checklist_missing: 'Sem checklist concluído ligado, a instalação só pode ser concluída por exceção autorizada.',
  team_empty: 'A equipe confirmada não pode ficar vazia.',
  visit_taken: 'Este dia e período já estão na agenda.',
  member_assigned: 'Esta pessoa está na equipe da instalação ou é responsável por chamado ativo. Ajuste isso antes de desvinculá-la do projeto.',
}
const byField: Record<string, string> = {
  team: 'Inclua pelo menos uma pessoa na equipe antes de confirmar.',
  membership_id: 'Só pessoas vinculadas ao projeto entram na equipe.',
  blocked_reason: 'Informe o motivo do bloqueio.',
  cancel_reason: 'Informe o motivo do cancelamento.',
  reason: 'Explique o motivo da exceção (pelo menos 10 caracteres).',
  visit_date: 'Informe a data.',
}

export function installationError(err: unknown, fallback?: string): string {
  if (err instanceof ApiError) {
    const known = byCode[err.code] ?? (err.status === 422 && err.field ? byField[err.field] : undefined)
    if (known) return known
  }
  return commercialError(err, fallback)
}
