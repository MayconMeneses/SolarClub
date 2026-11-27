import { ApiError } from '@/shared/api/client'

/** Mensagem de login por tipo de falha: cada uma diz o que fazer, sem revelar se a conta existe. */
export function loginErrorMessage(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Não foi possível entrar. Tente de novo.'
  switch (err.status) {
    case 0:
      return 'Sem conexão com o servidor. Verifique a internet e tente de novo.'
    case 400:
      return 'Confira o e-mail e a senha.'
    case 401:
      return 'E-mail ou senha incorretos.'
    case 429: {
      const minutes = err.retryAfterSeconds ? Math.max(1, Math.ceil(err.retryAfterSeconds / 60)) : undefined
      return minutes
        ? `Muitas tentativas. Aguarde ${minutes} ${minutes === 1 ? 'minuto' : 'minutos'} e tente de novo.`
        : 'Muitas tentativas. Aguarde alguns minutos e tente de novo.'
    }
    case 503:
      return 'O serviço está ocupado agora. Tente de novo em instantes.'
    default:
      return 'Não foi possível entrar agora. Tente de novo em instantes.'
  }
}
