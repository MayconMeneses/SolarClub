import { describe, expect, it } from 'vitest'
import { ApiError } from '@/shared/api/client'
import { ticketErrorMessage } from './portalErrors'

describe('erros ao enviar chamado (ADR 0032)', () => {
  it.each([
    [0, 'network', 'Sem conexão'],
    [409, 'ticket_limit', 'muitos chamados em aberto'],
    [409, 'ticket_not_active', 'já foi resolvido'],
    [429, 'too_many_attempts', 'Aguarde alguns minutos'],
    [404, 'not_found', 'não está mais disponível'],
    [500, 'internal', 'Seu texto continua aqui'],
  ])('%i %s', (status, code, text) => {
    expect(ticketErrorMessage(new ApiError(status, code, 'x'))).toContain(text)
  })
  it('sem erro, sem mensagem', () => expect(ticketErrorMessage(null)).toBe(''))
})
