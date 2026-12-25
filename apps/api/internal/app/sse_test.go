package app_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type sseEvent struct {
	ID, Type string
	Raw      string // linha data: como chegou (para conferir que nada além do previsto sai no evento)
	Data     struct {
		Seq         int64  `json:"seq"`
		Type        string `json:"type"`
		AggregateID string `json:"aggregate_id"`
	}
}

// sseConn lê um stream SSE em segundo plano; comentários (": ping") são ignorados.
type sseConn struct {
	events chan sseEvent
	done   chan struct{}
	cancel context.CancelFunc
}

func (c *client) openStream(lastEventID string) *sseConn {
	c.s.t.Helper()
	return c.openStreamAt("/api/v1/events", lastEventID)
}

func (c *client) openStreamAt(path, lastEventID string) *sseConn {
	c.s.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.s.origin+path, nil)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	res, err := c.http.Do(req)
	if err != nil {
		cancel()
		c.s.t.Fatalf("abrir stream: %v", err)
	}
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		cancel()
		c.s.t.Fatalf("stream: status %d, tipo %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	conn := &sseConn{events: make(chan sseEvent, 16), done: make(chan struct{}), cancel: cancel}
	c.s.t.Cleanup(cancel)
	go func() {
		defer close(conn.done)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev.Type != "" {
					conn.events <- ev
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, "id: "):
				ev.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				ev.Type = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.Raw = strings.TrimPrefix(line, "data: ")
				_ = json.Unmarshal([]byte(ev.Raw), &ev.Data)
			}
		}
	}()
	return conn
}

func (s *sseConn) next(t *testing.T, within time.Duration) (sseEvent, bool) {
	t.Helper()
	select {
	case ev := <-s.events:
		return ev, true
	case <-time.After(within):
		return sseEvent{}, false
	}
}

func (s *sseConn) closedWithin(within time.Duration) bool {
	select {
	case <-s.done:
		return true
	case <-time.After(within):
		return false
	}
}
