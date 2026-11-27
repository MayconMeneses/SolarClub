// Package events entrega avisos em tempo real (SSE) a partir do outbox (ADR 0009).
//
// O outbox é a fonte durável; o NOTIFY do PostgreSQL só acorda os leitores. Cada processo da API mantém UMA
// conexão dedicada em LISTEN (Hub) e cada stream, ao acordar, faz uma consulta curta com RLS da própria empresa.
package events

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const channel = "outbox_events"

// Hub distribui "acorde" para os streams abertos. Nunca bloqueia: canal com buffer 1 e envio não bloqueante,
// então vários avisos seguidos viram um só (o stream lê tudo o que houver depois do cursor).
type Hub struct {
	mu   sync.Mutex
	subs map[chan struct{}]struct{}
	log  *slog.Logger
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{subs: map[chan struct{}]struct{}{}, log: log}
}

// Subscribe devolve o canal de aviso e a função que encerra a inscrição.
func (h *Hub) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

// Wake acorda todos os streams (usado após cada NOTIFY e após reconectar o LISTEN).
func (h *Hub) Wake() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Run mantém a conexão LISTEN até ctx acabar, reconectando com espera crescente (1 s a 30 s).
func (h *Hub) Run(ctx context.Context, connString string) {
	backoff := time.Second
	for ctx.Err() == nil {
		err := h.listen(ctx, connString)
		if ctx.Err() != nil {
			return
		}
		h.log.WarnContext(ctx, "LISTEN do outbox caiu; reconectando", "err", err, "espera", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context, connString string) error {
	conn, err := pgx.Connect(ctx, connString)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return err
	}
	// Pode ter havido evento enquanto estava desconectado: todos releem a partir do próprio cursor.
	h.Wake()
	for {
		if _, err := conn.WaitForNotification(ctx); err != nil {
			return err
		}
		h.Wake()
	}
}
