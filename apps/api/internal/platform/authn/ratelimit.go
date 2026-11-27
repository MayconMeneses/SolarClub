package authn

import (
	"sync"
	"time"
)

// Limiter é uma janela fixa em memória por chave (IP, e-mail normalizado).
// Limitação conhecida: vale por processo. Com várias réplicas o limite efetivo se multiplica;
// a troca por armazenamento compartilhado entra com a escolha de hospedagem (docs/adr/0007).
type Limiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	now     func() time.Time
	buckets map[string]bucket
}

type bucket struct {
	start time.Time
	count int
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{max: max, window: window, now: time.Now, buckets: map[string]bucket{}}
}

// Allow conta a tentativa e diz se ainda está dentro do limite. retryAfter vale quando false.
func (l *Limiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.buckets) > 50_000 {
		l.prune(now)
	}
	b := l.buckets[key]
	if now.Sub(b.start) >= l.window {
		b = bucket{start: now}
	}
	b.count++
	l.buckets[key] = b
	if b.count > l.max {
		return false, b.start.Add(l.window).Sub(now)
	}
	return true, 0
}

func (l *Limiter) prune(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.start) >= l.window {
			delete(l.buckets, k)
		}
	}
}
