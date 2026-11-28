package commercial

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// versionPath lê proposalId e number da rota.
func versionPath(w http.ResponseWriter, r *http.Request) (uuid.UUID, int32, bool) {
	id, ok := pathUUID(w, r, "proposalId")
	if !ok {
		return uuid.Nil, 0, false
	}
	n, err := strconv.Atoi(chi.URLParam(r, "number"))
	if err != nil || n < 1 || n > 1_000_000 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
			httpserver.FieldError{Field: "number", Code: "invalid"})
		return uuid.Nil, 0, false
	}
	return id, int32(n), true
}

func (h *Handlers) getProposalVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := versionPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.version.read", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.ProposalVersion
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.read")
		if err != nil {
			return err
		}
		if _, err := reachProposal(ctx, q, a, id); err != nil {
			return err
		}
		out, err = loadVersion(ctx, q, id, number)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) saveProposalDraft(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := versionPath(w, r)
	if !ok {
		return
	}
	var req apitypes.ProposalDraftUpdate
	if !decodeFull(w, r, &req, "revision", "valid_until", "notes", "lines") {
		return
	}
	ev := audit.Event{Action: "proposal.version.save", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.ProposalVersion
	err := h.withDraft(r, p, id, number, func(ctx context.Context, q *dbgen.Queries, _ draftCtx, v dbgen.PropLockVersionRow) error {
		if int(v.Revision) != req.Revision {
			return conflictError{"version_conflict", "O rascunho foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		lines, subtotal, err := validLines(req.Lines)
		if err != nil {
			return err
		}
		notes, err := optionalText("notes", req.Notes, 4000)
		if err != nil {
			return err
		}
		if err := q.PropDeleteLines(ctx, v.ID); err != nil {
			return err
		}
		for i, l := range lines {
			if err := q.PropInsertLine(ctx, dbgen.PropInsertLineParams{ID: mustV7(), VersionID: v.ID, Position: int32(i + 1),
				Description: l.description, Quantity: l.quantity, Unit: l.unit, UnitPriceCents: l.unitPriceCents,
				TotalCents: l.totalCents}); err != nil {
				return err
			}
		}
		if err := q.PropSaveDraft(ctx, dbgen.PropSaveDraftParams{ValidUntil: pgDate(req.ValidUntil), Notes: notes,
			SubtotalCents: subtotal, ID: v.ID}); err != nil {
			return err
		}
		if out, err = loadVersion(ctx, q, id, number); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) sendProposalVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := versionPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.version.send", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.ProposalVersion
	err := h.withDraft(r, p, id, number, func(ctx context.Context, q *dbgen.Queries, dc draftCtx, v dbgen.PropLockVersionRow) error {
		lines, err := q.PropListLines(ctx, v.ID)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return invalidError{"lines", "empty"}
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		if !v.ValidUntil.Valid || v.ValidUntil.Time.Before(today.Time) {
			return invalidError{"valid_until", "required_future"}
		}
		if err := q.PropSend(ctx, v.ID); err != nil {
			return err
		}
		label := fmt.Sprintf("%s v%d", dc.prop.Code, v.Number)
		if err := logEvent(ctx, q, dc.prop.OpportunityID, &dc.membership, timelineEvent{kind: "proposal_sent", refID: &dc.prop.ID, label: &label}); err != nil {
			return err
		}
		if out, err = loadVersion(ctx, q, id, number); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// draftCtx leva a proposta e quem age para dentro das operações sobre o rascunho.
type draftCtx struct {
	prop       dbgen.PropGetRow
	membership uuid.UUID
}

// withDraft autoriza a escrita, confere alcance e oportunidade aberta e entrega a versão bloqueada, que precisa
// estar em rascunho (H11).
func (h *Handlers) withDraft(r *http.Request, p *authn.Principal, id uuid.UUID, number int32,
	fn func(context.Context, *dbgen.Queries, draftCtx, dbgen.PropLockVersionRow) error) error {
	return database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.write")
		if err != nil {
			return err
		}
		prop, err := reachProposal(ctx, q, a, id)
		if err != nil {
			return err
		}
		if closedStage(prop.OpportunityStage) {
			return conflictError{"opportunity_closed", "Oportunidade fechada: a proposta não muda mais"}
		}
		v, err := q.PropLockVersion(ctx, dbgen.PropLockVersionParams{ProposalID: id, Number: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if v.Status != "draft" {
			return conflictError{"version_locked", "Versão enviada não pode ser alterada. Crie uma versão nova."}
		}
		return fn(ctx, q, draftCtx{prop: prop, membership: a.membership}, v)
	})
}

func loadVersion(ctx context.Context, q *dbgen.Queries, proposalID uuid.UUID, number int32) (apitypes.ProposalVersion, error) {
	v, err := q.PropGetVersion(ctx, dbgen.PropGetVersionParams{ProposalID: proposalID, Number: number})
	if errors.Is(err, pgx.ErrNoRows) {
		return apitypes.ProposalVersion{}, errNotFound
	}
	if err != nil {
		return apitypes.ProposalVersion{}, err
	}
	rows, err := q.PropListLines(ctx, v.ID)
	if err != nil {
		return apitypes.ProposalVersion{}, err
	}
	out := apitypes.ProposalVersion{ProposalId: proposalID, Number: int(v.Number), Status: apitypes.ProposalVersionStatus(v.Status),
		Revision: int(v.Revision), ValidUntil: apiDate(v.ValidUntil), Notes: v.Notes, SubtotalCents: v.SubtotalCents,
		TotalCents: v.TotalCents, CreatedAt: v.CreatedAt, SentAt: v.SentAt, AcceptedAt: v.AcceptedAt,
		Lines: make([]apitypes.ProposalLine, 0, len(rows))}
	for _, l := range rows {
		out.Lines = append(out.Lines, apitypes.ProposalLine{Position: int(l.Position), Description: l.Description,
			Quantity: l.Quantity, Unit: l.Unit, UnitPriceCents: l.UnitPriceCents, TotalCents: l.TotalCents})
	}
	return out, nil
}
