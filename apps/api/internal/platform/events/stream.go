package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// visibility diz qual permissão é exigida para receber cada tipo de evento. Tipo fora do mapa nunca é enviado:
// negar por padrão. owned=true: quem tem só escopo "self" recebe apenas eventos cujo payload interno traz o
// próprio membership em owner_membership_id (ADR 0015); escopo de empresa recebe todos. project=true: quem tem escopo
// de projeto recebe só o que é dos projetos a que está vinculado agora (project_id no payload interno, ADR 0050).
type rule struct {
	perm    string
	owned   bool
	project bool
}

var visibility = map[string]rule{
	"tenant.member.revoked": {perm: "tenant.member.read"},
	"opportunity.changed":   {perm: "opportunity.record.read", owned: true},
	"ticket.changed":        {perm: "ticket.record.read", owned: true, project: true},
}

// target é o que o payload interno do outbox diz sobre o alcance do evento (nunca enviado ao navegador).
type target struct {
	Owner   uuid.UUID `json:"owner_membership_id"`
	Project uuid.UUID `json:"project_id"`
	// Customer decide o alcance no portal do cliente (ADR 0053).
	Customer uuid.UUID `json:"customer_id"`
}

func targetOf(payload []byte) target {
	var t target
	_ = json.Unmarshal(payload, &t)
	return t
}

// visible aplica a regra do tipo às permissões efetivas de quem está conectado.
// projects são os projetos vinculados à pessoa.
func visible(g authorization.Grants, projects []uuid.UUID, eventType string, payload []byte) bool {
	r, known := visibility[eventType]
	if !known {
		return false
	}
	switch s := g.ScopeOf(r.perm); {
	case s >= authorization.ScopeTenant:
		return true
	case s == authorization.ScopeSelf && r.owned:
		owner := targetOf(payload).Owner
		return owner != uuid.Nil && owner == g.MembershipID
	case s == authorization.ScopeProject && r.project:
		return slices.Contains(projects, targetOf(payload).Project)
	}
	return false
}

// Stream é o handler de GET /api/v1/events. Montado depois de authn.RequireSession e SEM o prazo por requisição.
type Stream struct {
	Pool      *pgxpool.Pool
	Hub       *Hub
	Heartbeat time.Duration
	Stopping  <-chan struct{} // fechado no shutdown do servidor: streams não ficam "ativos" para sempre
	Log       *slog.Logger
}

// ErrStreamEnd encerra o stream com session.changed: quem está conectado perdeu o acesso.
var ErrStreamEnd = errors.New("events: encerrar stream")

// sessionChanged é o último bloco antes de encerrar por mudança na sessão (revogada, expirada, outra empresa).
// Aviso explícito: o fim da conexão sozinho não basta — o WebKit atrás de proxy não acusou o fechamento (E2E) e
// proxies/CDNs podem segurar a conexão. O cliente fecha o EventSource e recarrega a sessão. Sem `id:` (não mexe
// no Last-Event-ID); `data` não pode ser vazio, senão o navegador não despacha o evento.
const sessionChanged = "event: session.changed\ndata: {}\n\n"

// eventData é tudo o que sai no evento: nada de nome, e-mail ou conteúdo; o cliente recarrega os dados pela API.
type eventData struct {
	Seq         int64     `json:"seq"`
	Type        string    `json:"type"`
	AggregateID uuid.UUID `json:"aggregate_id"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (s *Stream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	if p == nil || p.TenantID == nil {
		httpserver.WriteProblem(w, r, http.StatusConflict, "tenant_not_selected", "Escolha uma empresa para continuar")
		return
	}
	tenantID := *p.TenantID
	ctx := r.Context()

	var cursor int64
	if v := r.Header.Get("Last-Event-ID"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Last-Event-ID inválido")
			return
		}
		cursor = n
	} else {
		err := database.InTenantTx(ctx, s.Pool, tenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			var err error
			cursor, err = q.CurrentOutboxSeq(ctx)
			return err
		})
		if err != nil {
			s.Log.ErrorContext(ctx, "cursor inicial do stream", "request_id", httpserver.RequestID(ctx), "err", err)
			httpserver.Internal(w, r)
			return
		}
	}

	s.run(w, r, p, tenantID, func(rc *http.ResponseController) error {
		var err error
		cursor, err = s.deliver(ctx, rc, w, p.UserID, tenantID, cursor)
		return err
	})
}

// run mantém a conexão aberta: confere a sessão, chama deliver a cada aviso ou batida e encerra com a sessão, o
// cliente ou o servidor. Comum ao stream da equipe e ao do portal.
func (s *Stream) run(w http.ResponseWriter, r *http.Request, p *authn.Principal, tenantID uuid.UUID, deliver func(*http.ResponseController) error) {
	ctx := r.Context()
	wake, unsubscribe := s.Hub.Subscribe()
	defer unsubscribe()
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// retry: o navegador reconecta em 5 s e reenvia Last-Event-ID (o EventSource faz isso sozinho).
	if err := s.write(rc, w, "retry: 5000\n: conectado\n\n"); err != nil {
		return
	}
	ticker := time.NewTicker(s.Heartbeat)
	defer ticker.Stop()

	for {
		// A cada volta: sessão ainda válida? mesma empresa? Heartbeat NÃO renova a inatividade da sessão.
		if !s.sessionStillValid(ctx, p, tenantID) {
			s.endForSession(ctx, rc, w)
			return
		}
		if err := deliver(rc); err != nil {
			if errors.Is(err, ErrStreamEnd) {
				s.endForSession(ctx, rc, w)
			} else if ctx.Err() == nil {
				s.Log.WarnContext(ctx, "stream encerrado", "request_id", httpserver.RequestID(ctx), "err", err)
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.Stopping:
			return
		case <-wake:
		case <-ticker.C:
			if err := s.write(rc, w, ": ping\n\n"); err != nil {
				return
			}
		}
	}
}

func (s *Stream) endForSession(ctx context.Context, rc *http.ResponseController, w http.ResponseWriter) {
	if ctx.Err() == nil {
		_ = s.write(rc, w, sessionChanged)
	}
}

func (s *Stream) sessionStillValid(ctx context.Context, p *authn.Principal, tenantID uuid.UUID) bool {
	var sess database.ResolvedSession
	err := database.InAnonymousTx(ctx, s.Pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		var err error
		sess, err = database.ResolveSession(ctx, tx, p.TokenHash)
		return err
	})
	// Revogada, expirada, token girado (troca de empresa) ou membership suspenso: o stream acaba.
	return err == nil && sess.ActiveTenantID != nil && *sess.ActiveTenantID == tenantID
}

// deliver envia os eventos depois do cursor que a pessoa pode ver e devolve o novo cursor.
func (s *Stream) deliver(ctx context.Context, rc *http.ResponseController, w http.ResponseWriter, userID, tenantID uuid.UUID, cursor int64) (int64, error) {
	for {
		var rows []dbgen.ListOutboxAfterRow
		var grants authorization.Grants
		var projects []uuid.UUID
		err := database.InTenantTx(ctx, s.Pool, tenantID, userID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			var err error
			if grants, err = authorization.Load(ctx, q); err != nil {
				return err
			}
			rows, err = q.ListOutboxAfter(ctx, dbgen.ListOutboxAfterParams{AfterSeq: cursor, MaxRows: 100})
			if err != nil || len(rows) == 0 {
				return err
			}
			projects, err = q.MemberProjectIDs(ctx, grants.MembershipID)
			return err
		})
		if errors.Is(err, authorization.ErrNoActiveMembership) {
			return cursor, ErrStreamEnd
		}
		if err != nil {
			return cursor, err
		}
		for _, row := range rows {
			if row.Seq == nil {
				continue
			}
			cursor = *row.Seq
			if !visible(grants, projects, row.EventType, row.Payload) {
				continue
			}
			data, _ := json.Marshal(eventData{Seq: cursor, Type: row.EventType, AggregateID: row.AggregateID, OccurredAt: row.CreatedAt.UTC()})
			if err := s.write(rc, w, fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", cursor, row.EventType, data)); err != nil {
				return cursor, err
			}
		}
		if len(rows) < 100 {
			return cursor, nil
		}
	}
}

// write envia e descarrega com prazo: cliente lento não segura o servidor.
func (s *Stream) write(rc *http.ResponseController, w http.ResponseWriter, chunk string) error {
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := w.Write([]byte(chunk)); err != nil {
		return err
	}
	return rc.Flush()
}
