package storage

import (
	"bytes"
	"encoding/binary"
)

// Metadados de imagem (docs/adr/0034): a foto do celular costuma trazer a localização de onde foi tirada. O navegador
// remove antes de enviar (apps/web/src/shared/imageMetadata.ts); aqui o servidor confere, sem confiar nele. A lista é
// do que PODE: o que não estiver nela, inclusive dado depois do fim da imagem e arquivo malformado, é recusado.

// orientationExif é o único EXIF aceito: um TIFF com a orientação (1 a 8) e mais nada.
var orientationExif = []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")

const orientationAt = 25 // byte menos significativo do valor da orientação

var pngAllowed = map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true,
	"cHRM": true, "sRGB": true, "iCCP": true, "sBIT": true, "bKGD": true, "pHYs": true}

// ImageIsClean diz se a imagem só tem o necessário para ser desenhada.
func ImageIsClean(contentType string, data []byte) bool {
	switch contentType {
	case "image/jpeg":
		return jpegIsClean(data)
	case "image/png":
		return pngIsClean(data)
	}
	return false
}

func jpegIsClean(d []byte) bool {
	if len(d) < 4 || d[0] != 0xFF || d[1] != 0xD8 {
		return false
	}
	scanned := false
	for i := 2; i+2 <= len(d); {
		if d[i] != 0xFF {
			return false
		}
		m := d[i+1]
		if m == 0xD9 {
			return scanned && i+2 == len(d) // nada depois do fim
		}
		if i+4 > len(d) {
			return false
		}
		n := int(binary.BigEndian.Uint16(d[i+2:]))
		if n < 2 || i+2+n > len(d) || !jpegSegmentAllowed(m, d[i+4:i+2+n]) {
			return false
		}
		i += 2 + n
		if m != 0xDA {
			continue
		}
		scanned = true
		for i+1 < len(d) && (d[i] != 0xFF || d[i+1] == 0 || (d[i+1] >= 0xD0 && d[i+1] <= 0xD7)) {
			i++
		}
	}
	return false
}

func jpegSegmentAllowed(m byte, body []byte) bool {
	switch {
	case m >= 0xC0 && m <= 0xCF, m >= 0xDA && m <= 0xDD: // quadro, tabelas e varredura
		return true
	case m == 0xE0:
		return bytes.HasPrefix(body, []byte("JFIF\x00"))
	case m == 0xE1:
		return len(body) == len(orientationExif) && body[orientationAt] >= 1 && body[orientationAt] <= 8 &&
			bytes.Equal(body[:orientationAt], orientationExif[:orientationAt]) &&
			bytes.Equal(body[orientationAt+1:], orientationExif[orientationAt+1:])
	case m == 0xE2:
		return bytes.HasPrefix(body, []byte("ICC_PROFILE\x00"))
	case m == 0xEE:
		return bytes.HasPrefix(body, []byte("Adobe"))
	}
	return false
}

func pngIsClean(d []byte) bool {
	const sig = "\x89PNG\r\n\x1a\n"
	if !bytes.HasPrefix(d, []byte(sig)) {
		return false
	}
	for i := len(sig); i+12 <= len(d); {
		n := int64(binary.BigEndian.Uint32(d[i:]))
		kind := string(d[i+4 : i+8])
		end := int64(i) + 12 + n
		if end > int64(len(d)) || !pngAllowed[kind] || (kind == "IHDR") != (i == len(sig)) {
			return false
		}
		if kind == "IEND" {
			return end == int64(len(d))
		}
		i = int(end)
	}
	return false
}
