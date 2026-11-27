import { describe, expect, it } from 'vitest'
import { centsToInput, formatDate, formatQuantity, parseMoney, parseQuantity } from './format'

describe('dinheiro e quantidade', () => {
  it('lê valores em reais como centavos inteiros', () => {
    expect(parseMoney('1.234,56')).toBe(123456)
    expect(parseMoney('1234,5')).toBe(123450)
    expect(parseMoney('R$ 10')).toBe(1000)
    expect(parseMoney('0,01')).toBe(1)
    expect(parseMoney('')).toBeNull()
    expect(parseMoney('12,345')).toBeUndefined()
    expect(parseMoney('1.23,00')).toBeUndefined()
    expect(parseMoney('-5')).toBeUndefined()
    expect(parseMoney('abc')).toBeUndefined()
  })

  it('ida e volta do campo de edição', () => {
    expect(centsToInput(123405)).toBe('1234,05')
    expect(parseMoney(centsToInput(99))).toBe(99)
    expect(centsToInput(null)).toBe('')
  })

  it('quantidade aceita vírgula e até 3 casas, sempre positiva', () => {
    expect(parseQuantity('2,5')).toBe('2.5')
    expect(parseQuantity('16')).toBe('16')
    expect(parseQuantity('0')).toBeUndefined()
    expect(parseQuantity('1,2345')).toBeUndefined()
    expect(formatQuantity('2.500')).toBe('2,5')
    expect(formatQuantity('16.000')).toBe('16')
  })

  it('data sem fuso horário', () => {
    expect(formatDate('2026-12-01')).toBe('01/12/2026')
    expect(formatDate(null)).toBe('—')
  })
})
