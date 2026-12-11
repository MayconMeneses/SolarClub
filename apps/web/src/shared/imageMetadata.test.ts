import { describe, expect, it } from 'vitest'
import { InvalidImageError, withoutMetadata } from './imageMetadata'

const b = (s: string) => Uint8Array.from(s, (c) => c.charCodeAt(0))
const seg = (m: number, body: string) => `\xff${String.fromCharCode(m, (body.length + 2) >> 8, (body.length + 2) & 255)}${body}`
const chunk = (kind: string, body: string) => `\0\0\0${String.fromCharCode(body.length)}${kind}${body}crc.`
const run = async (type: string, data: string) => {
  const out = new Uint8Array(await (await withoutMetadata(new File([b(data)], 'a', { type }))).arrayBuffer())
  return String.fromCharCode(...out)
}
const jpeg = (s: string) => run('image/jpeg', s)

const jfif = seg(0xe0, 'JFIF\0..')
const icc = seg(0xe2, 'ICC_PROFILE\0cor')
const scan = seg(0xda, 'abc') + 'dados\xff\0mais\xff\xd0fim' + seg(0xc4, 'tabela') + seg(0xda, 'x') + 'y'
const tail = seg(0xc0, 'quadro') + scan + '\xff\xd9'
// TIFF com GPS (0x8825) e orientação 6, nas duas ordens de bytes.
const exifBig = 'Exif\0\0MM\0\x2a\0\0\0\x08\0\x02\x01\x12\0\x03\0\0\0\x01\0\x06\0\0\x88\x25\0\x04\0\0\0\x01\0\0\0\x26\0\0\0\0-23.5505'
const exifLittle = 'Exif\0\0II\x2a\0\x08\0\0\0\x01\0\x12\x01\x03\0\x01\0\0\0\x06\0\0\0\0\0\0\0-23.5505'
// Igual ao orientationExif do servidor (image_metadata.go), com valor 6.
const onlyOrientation = seg(0xe1, 'Exif\0\0MM\0\x2a\0\0\0\x08\0\x01\x01\x12\0\x03\0\0\0\x01\0\x06\0\0\0\0\0\0')

describe('remove os metadados da foto (ADR 0034)', () => {
  it('tira localização, XMP, IPTC, comentário e o que vem depois do fim', async () => {
    const dirty = '\xff\xd8' + jfif + seg(0xe1, 'http://ns.adobe.com/xap GPS') + icc + seg(0xe2, 'MPF\0') + seg(0xe0, 'JFXX\0') + seg(0xed, 'IPTC') + seg(0xfe, 'oi') + tail + 'video GPS'
    expect(await jpeg(dirty)).toBe('\xff\xd8' + jfif + icc + tail)
  })
  it.each([exifBig, exifLittle])('do EXIF fica só a orientação', async (exif) => {
    const out = await jpeg('\xff\xd8' + jfif + seg(0xe1, exif) + tail)
    expect(out).toBe('\xff\xd8' + onlyOrientation + jfif + tail)
    expect(out).not.toContain('-23.5505')
  })
  it('EXIF ilegível sai inteiro', async () => expect(await jpeg('\xff\xd8' + seg(0xe1, 'Exif\0\0MM') + tail)).toBe('\xff\xd8' + tail))
  it('imagem limpa não muda', async () => expect(await jpeg('\xff\xd8' + jfif + tail)).toBe('\xff\xd8' + jfif + tail))
  it('PNG: tira EXIF, texto e sobra', async () => {
    const sig = '\x89PNG\r\n\x1a\n'
    const [h, d, e] = [chunk('IHDR', 'h'), chunk('IDAT', 'd'), chunk('IEND', '')]
    expect(await run('image/png', sig + h + chunk('eXIf', 'GPS') + chunk('tEXt', 'GPS') + chunk('gAMA', 'g') + d + e + 'GPS')).toBe(sig + h + chunk('gAMA', 'g') + d + e)
  })
  it.each([
    ['image/jpeg', '\xff\xd8' + tail.slice(0, -2)],
    ['image/jpeg', '%PDF-1.4'],
    ['image/png', '\x89PNG\r\n\x1a\n' + chunk('IHDR', 'h')],
    ['application/pdf', '%PDF-1.4'],
  ])('recusa arquivo que não dá para ler (%s)', (type, data) => expect(run(type, data)).rejects.toThrow(InvalidImageError))
})
