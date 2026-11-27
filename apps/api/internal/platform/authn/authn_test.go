package authn

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	h, err := NewHasher(2)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	phc, err := h.Hash(ctx, "uma frase longa de teste sintética")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(phc, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("formato PHC inesperado: %s", phc)
	}
	if ok, err := h.Verify(ctx, "uma frase longa de teste sintética", phc); err != nil || !ok {
		t.Fatalf("senha correta recusada: %v %v", ok, err)
	}
	if ok, _ := h.Verify(ctx, "outra frase longa de teste sintética", phc); ok {
		t.Fatal("senha errada aceita")
	}
	if ok, err := h.Verify(ctx, "qualquer", ""); ok || err != nil {
		t.Fatalf("hash vazio deve verificar contra o fictício e devolver false sem erro: %v %v", ok, err)
	}
	phc2, _ := h.Hash(ctx, "uma frase longa de teste sintética")
	if phc2 == phc {
		t.Fatal("sal repetido entre dois hashes")
	}
}

func TestVerifyRejectsTamperedParameters(t *testing.T) {
	h, _ := NewHasher(1)
	for _, phc := range []string{
		"$argon2id$v=19$m=4194304,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA", // memória absurda
		"$argon2id$v=19$m=19456,t=99,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",  // iterações absurdas
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",    // variante errada
		"$argon2id$v=16$m=19456,t=2,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",   // versão errada
		"lixo",
	} {
		if ok, err := h.Verify(context.Background(), "x", phc); ok || err == nil {
			t.Errorf("hash adulterado aceito: %q (%v, %v)", phc, ok, err)
		}
	}
}

func TestHasherHonorsCancellationWhenSaturated(t *testing.T) {
	h, _ := NewHasher(1)
	h.slots <- struct{}{} // ocupa o único slot
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "uma frase longa de teste sintética"); err == nil {
		t.Fatal("deveria desistir quando o contexto expira com o semáforo cheio")
	}
	<-h.slots
}

func TestPasswordPolicy(t *testing.T) {
	if ValidatePolicy("curta demais") == nil {
		t.Error("senha com menos de 15 caracteres aceita")
	}
	if ValidatePolicy(strings.Repeat("a", 129)) == nil {
		t.Error("senha acima do máximo aceita")
	}
	if err := ValidatePolicy("frase com acentuação ok"); err != nil {
		t.Errorf("passphrase válida recusada: %v", err)
	}
}

func TestCSRFBoundToSessionToken(t *testing.T) {
	c := NewCSRF([]byte("0123456789abcdef0123456789abcdef"))
	a, _ := NewSessionToken()
	b, _ := NewSessionToken()
	ta := c.Token(a.Hash)
	if !c.Valid(a.Hash, ta) {
		t.Fatal("token CSRF válido recusado")
	}
	if c.Valid(b.Hash, ta) {
		t.Fatal("token CSRF de outra sessão aceito")
	}
	if c.Valid(a.Hash, "") {
		t.Fatal("token CSRF vazio aceito")
	}
	other := NewCSRF([]byte("ffffffffffffffffffffffffffffffff"))
	if other.Valid(a.Hash, ta) {
		t.Fatal("token CSRF de outro segredo aceito")
	}
}

func TestSessionTokenRandomAndCookieHardened(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		tok, err := NewSessionToken()
		if err != nil || len(tok.Value) != 43 || seen[tok.Value] {
			t.Fatalf("token fraco ou repetido: %q %v", tok.Value, err)
		}
		seen[tok.Value] = true
	}
	c := SessionCookie("v", time.Now().Add(time.Hour))
	if !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.Name != "__Host-session" {
		t.Fatalf("cookie sem os atributos exigidos: %+v", c)
	}
}

func TestLimiterWindowAndConcurrency(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewLimiter(3, time.Minute)
	l.now = func() time.Time { return now }
	for i := range 3 {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatalf("tentativa %d recusada dentro do limite", i+1)
		}
	}
	ok, retry := l.Allow("k")
	if ok || retry <= 0 || retry > time.Minute {
		t.Fatalf("4ª tentativa deveria ser recusada com Retry-After: %v %v", ok, retry)
	}
	if ok, _ := l.Allow("outra"); !ok {
		t.Fatal("chaves diferentes não podem compartilhar limite")
	}
	now = now.Add(time.Minute)
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("janela nova deveria liberar")
	}

	conc := NewLimiter(1000, time.Minute)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				conc.Allow("mesma")
			}
		}()
	}
	wg.Wait()
	if ok, _ := conc.Allow("mesma"); ok {
		t.Fatal("contagem concorrente perdeu tentativas (1001ª deveria ser recusada)")
	}
}

// Custo de uma verificação Argon2id com os parâmetros de produção (referência para dimensionar concorrência).
func BenchmarkVerify(b *testing.B) {
	h, _ := NewHasher(1)
	phc, _ := h.Hash(context.Background(), "uma frase longa de benchmark sintética")
	b.ResetTimer()
	for range b.N {
		_, _ = h.Verify(context.Background(), "uma frase longa de benchmark sintética", phc)
	}
}
