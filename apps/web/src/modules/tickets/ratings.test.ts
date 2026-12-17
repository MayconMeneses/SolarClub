import { describe, expect, it } from 'vitest'
import { formatAverage } from './ratings'

describe('média das avaliações (ADR 0041)', () => {
  it.each([
    [3.5, '3,5'],
    [4, '4,0'],
    [3.7, '3,7'],
    [null, '—'],
    [undefined, '—'],
  ])('%s', (value, text) => expect(formatAverage(value)).toBe(text))
})
