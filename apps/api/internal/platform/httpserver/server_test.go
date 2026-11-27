package httpserver

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

// Cancelar o contexto (sinal do SO) encerra o servidor sem cortar a requisição em andamento.
func TestRunShutsDownGracefully(t *testing.T) {
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "terminou")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, NewServer(ln.Addr().String(), h, slog.New(slog.DiscardHandler)), ln, "", "", 5*time.Second)
	}()

	resCh := make(chan string, 1)
	go func() {
		res, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			resCh <- "erro: " + err.Error()
			return
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		resCh <- string(b)
	}()
	<-started
	cancel()
	if got := <-resCh; got != "terminou" {
		t.Fatalf("requisição em andamento foi cortada: %q", got)
	}
	if err := <-done; err != nil {
		t.Fatalf("Run deveria encerrar sem erro: %v", err)
	}
}
