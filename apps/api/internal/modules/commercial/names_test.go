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
