// Package httpserver reúne o que toda rota HTTP compartilha: IDs de requisição, recuperação de pânico,
// cabeçalhos de segurança, limite de corpo, checagem de origem, Problem Details e o servidor com shutdown gracioso.
package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
)

type ctxKey int

const requestIDKey ctxKey = iota

// RequestID devolve o ID gerado para a requisição atual ("" fora de uma requisição).
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// WithRequestID gera um ID novo por requisição. Não aceita o ID do cliente para não poluir os logs.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b [12]byte
		_, _ = rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// Recover transforma pânico em 500 genérico. O log registra a pilha, nunca o corpo da requisição.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					log.ErrorContext(r.Context(), "panic", "request_id", RequestID(r.Context()), "stack", string(debug.Stack()))
					Internal(w, r)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders aplica a política de cabeçalhos para respostas da API (sem HTML).
// HSTS fica para quando houver domínio definitivo (Especificação Técnica §12.1).
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// LimitBody limita o corpo; DecodeJSON converte o estouro em 413.
func LimitBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

// Deadline limita o tempo de cada requisição da API (consultas recebem o contexto com prazo).
func Deadline(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SameOrigin bloqueia métodos que alteram estado vindos de outra origem (CSRF, inclusive no login).
// Exige Origin igual à origem pública; Sec-Fetch-Site, quando presente, precisa ser same-origin.
func SameOrigin(publicOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isSafeMethod(r.Method) {
				site := r.Header.Get("Sec-Fetch-Site")
				if r.Header.Get("Origin") != publicOrigin || (site != "" && site != "same-origin") {
					WriteProblem(w, r, http.StatusForbidden, "origin_rejected", "Origem da requisição não permitida")
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isSafeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// AccessLog registra método, rota (padrão, não a URL), status e duração. Sem query, corpo, cookie ou e-mail.
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			route := chi.RouteContext(r.Context())
			pattern := ""
			if route != nil {
				pattern = route.RoutePattern()
			}
			log.InfoContext(r.Context(), "http_request", "request_id", RequestID(r.Context()), "method", r.Method,
				"route", pattern, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap permite a http.ResponseController alcançar o writer original (Flush para SSE no futuro).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }
