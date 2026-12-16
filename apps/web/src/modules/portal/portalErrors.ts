import { ApiError } from '@/shared/api/client'
import { InvalidImageError } from '@/shared/imageMetadata'

// Mensagens do portal do cliente (ADR 0031): dizem o que aconteceu e o que fazer, sem detalhe técnico.

/** Resgate do convite. Link vencido, usado, cancelado ou inexistente recebem a mesma resposta do servidor. */
export function redeemErrorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return err ? 'Não foi possível criar o acesso agora. Tente de novo.' : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
  if (err.status === 410) return 'Este link de convite não vale mais: venceu, já foi usado ou foi cancelado. Peça um novo à empresa.'
  if (err.status === 409) return 'Este e-mail já tem uma conta. Use outro e-mail.'
  if (err.status === 429) return 'Muitas tentativas. Aguarde alguns minutos e tente de novo.'
  if (err.status === 422 && err.field === 'password') return 'A senha precisa ter de 15 a 128 caracteres.'
  if (err.status === 422 && err.field === 'email') return 'Confira o e-mail.'
  if (err.status === 422 && err.field === 'display_name') return 'Confira o nome.'
  if (err.status === 400) return 'Este link de convite está incompleto. Abra o link exatamente como recebeu.'
  return 'Não foi possível criar o acesso agora. Tente de novo.'
}

/** Telas do portal já logado. */
export function portalErrorMessage(err: unknown, fallback = 'Não foi possível carregar agora. Tente de novo.'): string {
  if (!(err instanceof ApiError)) return err ? fallback : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
  if (err.status === 404) return 'Este documento não está mais disponível.'
  if (err.status === 503) return 'Documentos ainda não estão disponíveis neste ambiente.'
  return fallback
}

/** Abrir chamado e escrever nele (ADR 0032). */
export function ticketErrorMessage(err: unknown): string {
  const fallback = 'Não foi possível enviar agora. Seu texto continua aqui; tente de novo.'
  if (!(err instanceof ApiError)) return err ? fallback : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Seu texto continua aqui; verifique a internet e tente de novo.'
  if (err.code === 'ticket_limit') return 'Você já tem muitos chamados em aberto. Aguarde a empresa responder ou escreva em um deles.'
  if (err.code === 'ticket_not_active') return 'Este chamado já foi resolvido. Se o problema voltou, abra um novo.'
  if (err.status === 429) return 'Muitos envios seguidos. Aguarde alguns minutos e tente de novo.'
  if (err.status === 404) return 'Este chamado ou projeto não está mais disponível.'
  if (err.status === 422) return 'Confira o texto: ele não pode ficar vazio nem passar do tamanho.'
  return fallback
}

/** Avaliar o atendimento (ADR 0040). */
export function ratingErrorMessage(err: unknown): string {
  const fallback = 'Não foi possível enviar a avaliação agora. Tente de novo.'
  if (!(err instanceof ApiError)) return err ? fallback : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
  if (err.code === 'already_rated') return 'Este atendimento já foi avaliado.'
  if (err.code === 'ticket_not_resolved') return 'Este chamado voltou a ser atendido. Avalie quando ele for resolvido.'
  if (err.status === 429) return 'Muitos envios seguidos. Aguarde alguns minutos e tente de novo.'
  if (err.status === 404) return 'Este chamado não está mais disponível.'
  if (err.status === 422) return 'Escolha uma nota de 1 a 5. O comentário pode ter até 1000 caracteres.'
  return fallback
}

/** Enviar foto no chamado (ADR 0033). */
export function photoErrorMessage(err: unknown): string {
  const fallback = 'Não foi possível enviar a foto agora. Tente de novo.'
  if (err instanceof InvalidImageError) return 'Não foi possível ler esta foto. Envie outra, em JPG ou PNG.'
  if (!(err instanceof ApiError)) return err ? fallback : ''
  if (err.status === 0) return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
  if (err.code === 'photo_limit') return 'Este chamado já tem 5 fotos, que é o máximo.'
  if (err.code === 'ticket_not_active') return 'Este chamado já foi resolvido. Se o problema voltou, abra um novo.'
  if (err.code === 'checksum_mismatch') return 'A foto chegou incompleta. Envie de novo.'
  if (err.status === 422) return 'Envie a foto em JPG ou PNG, com até 10 MB.'
  if (err.status === 429) return 'Muitos envios seguidos. Aguarde alguns minutos e tente de novo.'
  if (err.status === 404) return 'Este chamado não está mais disponível.'
  if (err.status === 503) return 'O envio de fotos ainda não está disponível neste ambiente.'
  return fallback
}
