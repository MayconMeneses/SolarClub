package exports

import "testing"

func TestNeutralize(t *testing.T) {
	cases := map[string]string{
		"=1+1": "'=1+1", "+55 11": "'+55 11", "-x": "'-x", "@SOMA": "'@SOMA", "\tx": "'\tx", "\rx": "'\rx",
		"-5": "-5", "-12.50": "-12.50", "42": "42", "": "", "Rua A": "Rua A", "a=b": "a=b", "-": "'-",
	}
	for in, want := range cases {
		if got := neutralize(in); got != want {
			t.Errorf("neutralize(%q) = %q, esperava %q", in, got, want)
		}
	}
}
