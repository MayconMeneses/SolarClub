import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { downloadFile } from './download'

describe('baixar arquivo', () => {
  let clicked: HTMLAnchorElement[]
  const revoke = vi.fn()
  beforeEach(() => {
    clicked = []
    vi.useFakeTimers()
    revoke.mockClear()
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:sintetico', revokeObjectURL: revoke }))
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push(this)
    })
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('entrega o arquivo com o nome do servidor, sem cache, e solta a memória', async () => {
    const fetched = vi.fn(() =>
      Promise.resolve(
        new Response('conteúdo', { headers: { 'Content-Disposition': `attachment; filename="inversao.pdf"; filename*=UTF-8''invers%C3%A3o.pdf` } }),
      ),
    )
    vi.stubGlobal('fetch', fetched)
    await downloadFile('/api/v1/arquivo?token=sintetico')
    expect(fetched).toHaveBeenCalledWith('/api/v1/arquivo?token=sintetico', { cache: 'no-store' })
    expect(clicked).toHaveLength(1)
    expect(clicked[0]!.href).toBe('blob:sintetico')
    expect(clicked[0]!.download).toBe('inversão.pdf')
    expect(revoke).not.toHaveBeenCalled()
    vi.advanceTimersByTime(60_000)
    expect(revoke).toHaveBeenCalledWith('blob:sintetico')
  })

  it('usa o nome simples quando o servidor só manda esse', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('zip', { headers: { 'Content-Disposition': 'attachment; filename="exportacao-dados.zip"' } }))))
    await downloadFile('/x')
    expect(clicked[0]!.download).toBe('exportacao-dados.zip')
  })

  it('link vencido ou sem rede vira erro e nada é baixado', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{}', { status: 403 }))))
    await expect(downloadFile('/x')).rejects.toMatchObject({ status: 403, code: 'download_failed' })
    vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new TypeError('rede'))))
    await expect(downloadFile('/x')).rejects.toMatchObject({ status: 0, code: 'network' })
    expect(clicked).toHaveLength(0)
  })
})
