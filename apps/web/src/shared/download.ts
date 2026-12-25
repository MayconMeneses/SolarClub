import { ApiError } from '@/shared/api/client'

/** Nome que o servidor manda em Content-Disposition: `filename*=UTF-8''…` (documentos) ou só `filename="…"` (exportação). */
function serverName(res: Response): string {
  const header = res.headers.get('Content-Disposition') ?? ''
  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(header)?.[1]
  try {
    return encoded ? decodeURIComponent(encoded) : (/filename="([^"]+)"/i.exec(header)?.[1] ?? 'arquivo')
  } catch {
    return 'arquivo'
  }
}

/**
 * Baixa um arquivo sem navegar a página. `location.assign` também baixa, mas conta como navegação: o Firefox e o WebKit
 * encerram a conexão de avisos em tempo real (ADR 0050). O arquivo passa só pela memória da aba, sem cache.
 */
export async function downloadFile(url: string): Promise<void> {
  let res: Response
  let file: Blob
  try {
    res = await fetch(url, { cache: 'no-store' })
    if (!res.ok) throw new ApiError(res.status, 'download_failed', 'Não foi possível baixar agora.')
    file = await res.blob()
  } catch (e) {
    if (e instanceof ApiError) throw e
    throw new ApiError(0, 'network', 'Sem conexão com o servidor.')
  }
  const a = document.createElement('a')
  a.href = URL.createObjectURL(file)
  a.download = serverName(res)
  a.click()
  // O navegador ainda lê o endereço depois do clique; um minuto sobra para começar a gravar.
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000)
}
