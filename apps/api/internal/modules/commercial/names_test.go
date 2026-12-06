package commercial

import "testing"

func TestFileNamesAreSanitized(t *testing.T) {
	for in, want := range map[string]string{
		`..\..\pasta/conta de luz.pdf`: "conta de luz.pdf",
		"/etc/passwd":                  "passwd",
		"a\"b\r\n.pdf":                 "ab.pdf",
		"Conta Março.pdf":              "Conta Março.pdf",
	} {
		got, err := safeFileName(in)
		if err != nil || got != want {
			t.Errorf("safeFileName(%q) = %q, %v; esperava %q", in, got, err, want)
		}
	}
	// Achado deste teste: no Windows filepath.Base("/") devolvia "\" e o nome era aceito.
	for _, bad := range []string{"", "   ", "/", `\`, "..", "./."} {
		if got, err := safeFileName(bad); err == nil {
			t.Errorf("safeFileName(%q) aceito: %q", bad, got)
		}
	}
	if got := asciiName("Conta Março \"x\"/\r\n.pdf"); got != "Conta Mar_o _x____.pdf" {
		t.Errorf("asciiName: %q", got)
	}
}

// Extensão dupla (§13.4): o nome baixado sempre termina na extensão do tipo verificado.
func TestDownloadNameEndsWithVerifiedType(t *testing.T) {
	for _, c := range []struct{ name, ct, want string }{
		{"conta.pdf", "application/pdf", "conta.pdf"},
		{"CONTA.PDF", "application/pdf", "CONTA.PDF"},
		{"fatura.pdf.exe", "application/pdf", "fatura.pdf.exe.pdf"},
		{"pagina.html", "application/pdf", "pagina.html.pdf"},
		{"telhado.jpeg", "image/jpeg", "telhado.jpeg"},
		{"telhado.JPG", "image/jpeg", "telhado.JPG"},
		{"telhado.png", "image/jpeg", "telhado.png.jpg"},
		{"planta", "image/png", "planta.png"},
	} {
		if got := downloadName(c.name, c.ct); got != c.want {
			t.Errorf("downloadName(%q, %q) = %q; esperava %q", c.name, c.ct, got, c.want)
		}
	}
}
