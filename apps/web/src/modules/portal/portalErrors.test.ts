import { describe, expect, it } from 'vitest'
import { ApiError } from '@/shared/api/client'
import { photoErrorMessage, ratingErrorMessage, ticketErrorMessage } from './portalErrors'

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

describe('erros ao enviar foto (ADR 0033)', () => {
  it.each([
    [409, 'photo_limit', 'já tem 5 fotos'],
    [422, 'checksum_mismatch', 'incompleta'],
    [422, 'validation_failed', 'JPG ou PNG'],
    [503, 'documents_unavailable', 'não está disponível neste ambiente'],
    [500, 'internal', 'Tente de novo'],
  ])('%i %s', (status, code, text) => {
    expect(photoErrorMessage(new ApiError(status, code, 'x'))).toContain(text)
  })
})

describe('erros ao avaliar o atendimento (ADR 0040)', () => {
  it.each([
    [0, 'network', 'Sem conexão'],
    [409, 'already_rated', 'já foi avaliado'],
    [409, 'ticket_not_resolved', 'voltou a ser atendido'],
    [429, 'too_many_attempts', 'Aguarde alguns minutos'],
    [404, 'not_found', 'não está mais disponível'],
    [422, 'validation_failed', 'nota de 1 a 5'],
    [500, 'internal', 'Tente de novo'],
  ])('%i %s', (status, code, text) => {
    expect(ratingErrorMessage(new ApiError(status, code, 'x'))).toContain(text)
  })
  it('sem erro, sem mensagem', () => expect(ratingErrorMessage(null)).toBe(''))
})
