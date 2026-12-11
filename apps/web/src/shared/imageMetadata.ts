// Remove os metadados da foto antes do envio (ADR 0034): a imagem do celular costuma trazer a localização de onde foi
// tirada. Mexe só nos blocos do arquivo, sem recomprimir. O servidor confere com a mesma lista
// (apps/api/internal/platform/storage/image_metadata.go).

export class InvalidImageError extends Error {}

const text = (d: Uint8Array, at: number, n: number) => String.fromCharCode(...d.subarray(at, at + n))
const view = (d: Uint8Array) => new DataView(d.buffer, d.byteOffset, d.byteLength)

/** Sem a orientação, a foto tirada com o celular em pé apareceria deitada: é o único EXIF mantido. */
function orientationSegment(value: number): Uint8Array {
  const tiff = [0x4d, 0x4d, 0, 0x2a, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, value, 0, 0, 0, 0, 0, 0]
  const body = [0x45, 0x78, 0x69, 0x66, 0, 0, ...tiff]
  return Uint8Array.from([0xff, 0xe1, 0, body.length + 2, ...body])
}

function readOrientation(exif: Uint8Array): number {
  try {
    const v = view(exif)
    const little = text(exif, 6, 2) === 'II'
    const ifd = 6 + v.getUint32(10, little)
    const count = v.getUint16(ifd, little)
    for (let k = 0; k < count; k++) {
      const at = ifd + 2 + k * 12
      if (v.getUint16(at, little) === 0x0112) {
        const o = v.getUint16(at + 8, little)
        return o >= 1 && o <= 8 ? o : 1
      }
    }
  } catch {
    // EXIF ilegível: fica sem orientação.
  }
  return 1
}

function cleanJpeg(d: Uint8Array): Uint8Array[] {
  const start = d.subarray(0, 2)
  const out: Uint8Array[] = []
  let orientation = 1
  let scanned = false
  let i = 2
  while (i + 2 <= d.length) {
    if (d[i] !== 0xff) break
    const m = d[i + 1]!
    if (m === 0xff) {
      i++ // preenchimento permitido entre blocos
      continue
    }
    if (m === 0xd9) {
      if (!scanned) break
      const head = orientation === 1 ? [start] : [start, orientationSegment(orientation)]
      return [...head, ...out, d.subarray(i, i + 2)]
    }
    if (i + 4 > d.length) break
    const n = (d[i + 2]! << 8) | d[i + 3]!
    const end = i + 2 + n
    if (n < 2 || end > d.length) break
    const body = d.subarray(i + 4, end)
    const keep =
      (m >= 0xc0 && m <= 0xcf) ||
      (m >= 0xda && m <= 0xdd) ||
      (m === 0xe0 && text(body, 0, 5) === 'JFIF\0') ||
      (m === 0xe2 && text(body, 0, 12) === 'ICC_PROFILE\0') ||
      (m === 0xee && text(body, 0, 5) === 'Adobe')
    if (m === 0xe1 && text(body, 0, 6) === 'Exif\0\0') orientation = readOrientation(body)
    const from = i
    i = end
    if (m === 0xda) {
      scanned = true
      while (i + 1 < d.length && (d[i] !== 0xff || d[i + 1] === 0 || (d[i + 1]! >= 0xd0 && d[i + 1]! <= 0xd7))) i++
    }
    if (keep) out.push(d.subarray(from, i))
  }
  throw new InvalidImageError()
}

const pngAllowed = new Set(['IHDR', 'PLTE', 'IDAT', 'IEND', 'tRNS', 'gAMA', 'cHRM', 'sRGB', 'iCCP', 'sBIT', 'bKGD', 'pHYs'])

function cleanPng(d: Uint8Array): Uint8Array[] {
  const out = [d.subarray(0, 8)]
  const v = view(d)
  let i = 8
  while (i + 12 <= d.length) {
    const end = i + 12 + v.getUint32(i)
    const kind = text(d, i + 4, 4)
    if (end > d.length) break
    if (pngAllowed.has(kind)) out.push(d.subarray(i, end))
    if (kind === 'IEND') return out
    i = end
  }
  throw new InvalidImageError()
}

export async function withoutMetadata(f: File): Promise<File> {
  const d = new Uint8Array(await f.arrayBuffer())
  let parts: Uint8Array[]
  if (f.type === 'image/jpeg' && d[0] === 0xff && d[1] === 0xd8) parts = cleanJpeg(d)
  else if (f.type === 'image/png' && text(d, 0, 8) === '\x89PNG\r\n\x1a\n') parts = cleanPng(d)
  else throw new InvalidImageError()
  return new File(parts as BlobPart[], f.name, { type: f.type })
}
