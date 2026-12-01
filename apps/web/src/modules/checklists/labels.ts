import { ApiError, type ChecklistItemKind } from '@/shared/api/client'
import { commercialError } from '@/modules/commercial/errors'

export const kindLabel: Record<ChecklistItemKind, string> = {
  check: 'Conferência (feito / não feito)',
  text: 'Texto',
  photo: 'Foto',
}

export const kindOptions = (Object.keys(kindLabel) as ChecklistItemKind[]).map((value) => ({ value, label: kindLabel[value] }))

// Mensagens próprias dos modelos de checklist; o resto segue as mensagens gerais.
const byCode: Record<string, string> = {
  template_name_taken: 'Já existe um modelo com este nome.',
  draft_exists: 'Já existe uma versão em rascunho deste modelo.',
  version_published: 'Esta versão já foi publicada e não muda mais. Crie uma versão nova.',
  template_archived: 'Modelo arquivado. Reative o modelo ou escolha outro.',
  checklist_closed: 'Este checklist já foi concluído ou cancelado e não muda mais.',
  installation_closed: 'Esta instalação já foi concluída ou cancelada.',
  checklist_incomplete: 'Conclua o checklist ligado a esta vistoria antes de registrá-la como realizada.',
}
const byField: Record<string, string> = {
  requirements_source: 'Informe a origem dos requisitos antes de publicar.',
  items: 'Inclua pelo menos um item.',
  name: 'Informe o nome do modelo.',
  document_id: 'Escolha uma foto do local já verificada deste projeto.',
  template_id: 'Este modelo ainda não tem versão publicada.',
  installation_id: 'Instalação não encontrada neste projeto.',
  value: 'A resposta não combina com o tipo do item.',
  required_items: 'Responda todos os itens obrigatórios (conferência obrigatória marcada como feita) antes de concluir.',
  evidence: 'Uma das fotos deixou de valer como evidência. Escolha outra foto verificada.',
}

export function checklistError(err: unknown, fallback?: string): string {
  if (err instanceof ApiError) {
    const known = byCode[err.code] ?? (err.status === 422 && err.field ? byField[err.field] : undefined)
    if (known) return known
  }
  return commercialError(err, fallback)
}
