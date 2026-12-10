import { ApiError } from '@/shared/api/client'

// Envio de arquivo pelo link assinado de uso único (ADR 0013). O arquivo só existe na memória da página: nada vai para
// o armazenamento do navegador.

export async function sha256Hex(f: File): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', await f.arrayBuffer())
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, '0')).join('')
}

export async function putFile(url: string, f: File, contentType: string): Promise<void> {
  let res: Response
  try {
    res = await fetch(url, { method: 'PUT', body: f, headers: { 'Content-Type': contentType }, credentials: 'omit' })
  } catch {
    throw new ApiError(0, 'network', 'Sem conexão com o servidor.')
  }
  if (!res.ok) throw new ApiError(res.status, 'upload_failed', 'Envio recusado.')
}
