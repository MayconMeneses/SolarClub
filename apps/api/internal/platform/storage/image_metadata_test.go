package storage

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func seg(marker byte, body string) string {
	n := len(body) + 2
	return string([]byte{0xFF, marker, byte(n >> 8), byte(n)}) + body
}

func TestImageIsClean(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	var jb, pb bytes.Buffer
	if jpeg.Encode(&jb, img, nil) != nil || png.Encode(&pb, img) != nil {
		t.Fatal("imagem de teste")
	}
	j, p := jb.String(), pb.String()
	inJ := func(s string) string { return j[:2] + s + j[2:] }
	inP := func(kind, body string) string {
		n := len(body)
		return p[:33] + string([]byte{0, 0, byte(n >> 8), byte(n)}) + kind + body + "crc." + p[33:]
	}
	orient := func(v byte) string {
		b := bytes.Clone(orientationExif)
		b[orientationAt] = v
		return string(b)
	}
	for _, x := range []struct {
		what, ct, data string
		want           bool
	}{
		{"jpeg limpo", "image/jpeg", j, true},
		{"png limpo", "image/png", p, true},
		{"jpeg com jfif", "image/jpeg", inJ(seg(0xE0, "JFIF\x00\x01\x01")), true},
		{"jpeg só com orientação", "image/jpeg", inJ(seg(0xE1, orient(6))), true},
		{"orientação fora da faixa", "image/jpeg", inJ(seg(0xE1, orient(9))), false},
		{"orientação alterada", "image/jpeg", inJ(seg(0xE1, orient(6)[:31]+"x")), false},
		{"orientação com sobra", "image/jpeg", inJ(seg(0xE1, orient(6)+"GPS")), false},
		{"jpeg com exif", "image/jpeg", inJ(seg(0xE1, "Exif\x00\x00GPS")), false},
		{"jpeg com xmp", "image/jpeg", inJ(seg(0xE1, "http://ns.adobe.com/xap/1.0/\x00")), false},
		{"jpeg com jfxx", "image/jpeg", inJ(seg(0xE0, "JFXX\x00")), false},
		{"jpeg com mpf", "image/jpeg", inJ(seg(0xE2, "MPF\x00")), false},
		{"jpeg com iptc", "image/jpeg", inJ(seg(0xED, "Photoshop")), false},
		{"jpeg com comentário", "image/jpeg", inJ(seg(0xFE, "oi")), false},
		{"jpeg com exif antes do fim", "image/jpeg", j[:len(j)-2] + seg(0xE1, "Exif\x00\x00GPS") + j[len(j)-2:], false},
		{"jpeg com dado depois do fim", "image/jpeg", j + "GPS", false},
		{"jpeg cortado", "image/jpeg", j[:len(j)-2], false},
		{"jpeg sem imagem", "image/jpeg", "\xff\xd8\xff\xd9", false},
		{"png com exif", "image/png", inP("eXIf", "GPS"), false},
		{"png com texto", "image/png", inP("iTXt", "GPS"), false},
		{"png com cor", "image/png", inP("gAMA", "abcd"), true},
		{"png com dado depois do fim", "image/png", p + "GPS", false},
		{"png cortado", "image/png", p[:len(p)-12], false},
		{"png com tamanho mentiroso", "image/png", p[:33] + "\xff\xff\xff\xffIDAT" + p[33:], false},
		{"tipo trocado", "image/png", j, false},
		{"pdf", "application/pdf", "%PDF-", false},
		{"vazio", "image/jpeg", "", false},
	} {
		if got := ImageIsClean(x.ct, []byte(x.data)); got != x.want {
			t.Errorf("%s: %v", x.what, got)
		}
	}
}

func FuzzImageIsClean(f *testing.F) {
	f.Add([]byte("\xff\xd8\xff\xda\x00\x02\xff\xd9"))
	f.Add([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x00IEND...."))
	f.Fuzz(func(_ *testing.T, d []byte) {
		ImageIsClean("image/jpeg", d)
		ImageIsClean("image/png", d)
	})
}
