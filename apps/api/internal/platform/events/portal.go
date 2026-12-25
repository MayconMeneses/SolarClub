package events

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// PortalChanged é o único aviso do portal do cliente (ADR 0053). No outbox, diz que algo do cliente pode ter mudado;
// nunca é enviado à equipe (fora do mapa visibility).
const PortalChanged = "portal.changed"

// portalSources são os eventos internos que podem mudar o que o cliente vê. O payload precisa trazer customer_id.
var portalSources = map[string]bool{PortalChanged: true, "ticket.changed": true}

var viewMark = regexp.MustCompile("^[0-9a-f]{64}$")

// PortalStream é o handler de GET /api/v1/portal/events. Montado depois de RequireSessionNoRenew e PortalOnly.
//
// O aviso só sai quando muda algo que a conta vê: a cada evento interno do cliente, o servidor remonta o que as telas
// do portal mostram e compara a impressão digital. Nota interna, técnico ou peça não geram aviso, e a sequência do
// outbox (comum a todas as empresas) não aparece: o `id` é a própria impressão digital.
type PortalStream struct {
	Stream
	// Account relê a conta de portal; devolve ErrStreamEnd se o acesso acabou.
	Account func(ctx context.Context, q *dbgen.Queries, p *authn.Principal) (dbgen.PortalAccountCustomerRow, error)
	// View devolve tudo o que as telas do portal mostram para a conta.
	View func(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow) (any, error)
}

func (s *PortalStream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.PrincipalFrom(r.Context())
	if p == nil || p.TenantID == nil || p.PortalCustomerID == nil {
		httpserver.Forbidden(w, r)
		return
	}
	sent := r.Header.Get("Last-Event-ID")
	if sent != "" && !viewMark.MatchString(sent) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Last-Event-ID inválido")
		return
	}
	ctx, tenantID := r.Context(), *p.TenantID
	cursor := int64(-1) // antes da primeira volta: compara sempre, para não perder o que mudou enquanto a tela abria
	s.run(w, r, p, tenantID, func(rc *http.ResponseController) error {
		mark, next := "", cursor
		err := database.InTenantTx(ctx, s.Pool, tenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			acct, err := s.Account(ctx, q, p)
			if err != nil {
				return err
			}
			var changed bool
			if next, changed, err = portalChanges(ctx, q, cursor, acct.CustomerID); err != nil || !changed {
				return err
			}
			view, err := s.View(ctx, q, acct)
			if err != nil {
				return err
			}
			mark, err = fingerprint(view)
			return err
		})
		if err != nil {
			return err
		}
		cursor = next
		if mark == "" || mark == sent {
			return nil
		}
		sent = mark
		return s.write(rc, w, "id: "+mark+"\nevent: "+PortalChanged+"\ndata: {}\n\n")
	})
}

// portalChanges avança o cursor até o fim da fila e diz se algum evento é do cliente.
func portalChanges(ctx context.Context, q *dbgen.Queries, cursor int64, customer uuid.UUID) (int64, bool, error) {
	if cursor < 0 {
		seq, err := q.CurrentOutboxSeq(ctx)
		return seq, true, err
	}
	changed := false
	for {
		rows, err := q.ListOutboxAfter(ctx, dbgen.ListOutboxAfterParams{AfterSeq: cursor, MaxRows: 100})
		if err != nil {
			return cursor, false, err
		}
		for _, row := range rows {
			if row.Seq == nil {
				continue
			}
			cursor = *row.Seq
			changed = changed || portalSources[row.EventType] && customer != uuid.Nil && targetOf(row.Payload).Customer == customer
		}
		if len(rows) < 100 {
			return cursor, changed, nil
		}
	}
}

func fingerprint(view any) (string, error) {
	data, err := json.Marshal(view)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
