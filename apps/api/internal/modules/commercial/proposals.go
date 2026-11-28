package commercial

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

func (h *Handlers) listProposals(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.record.list", ResourceType: "opportunity", ResourceID: &oppID}
	out := apitypes.ProposalList{Items: []apitypes.ProposalSummary{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.read")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		rows, err := q.PropListByOpportunity(ctx, oppID)
		for _, x := range rows {
			out.Items = append(out.Items, apitypes.ProposalSummary{Id: x.ID, Code: x.Code, Title: x.Title, CreatedAt: x.CreatedAt,
				LatestVersionNumber: int(x.LatestNumber), LatestStatus: apitypes.ProposalVersionStatus(x.LatestStatus),
				LatestTotalCents: x.LatestTotalCents})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createProposal(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	var req apitypes.ProposalCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "proposal.record.create", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.Proposal
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.write")
		if err != nil {
			return err
		}
		opp, err := q.CrmLockOpportunity(ctx, dbgen.CrmLockOpportunityParams{ID: oppID, Owner: a.owner()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if closedStage(opp.Stage) {
			return conflictError{"opportunity_closed", "Oportunidade fechada não recebe proposta nova"}
		}
		title, err := requiredText("title", req.Title, 200)
		if err != nil {
			return err
		}
		n, err := q.NextCounter(ctx, "proposal")
		if err != nil {
			return err
		}
		if err := q.PropCreate(ctx, dbgen.PropCreateParams{ID: id, OpportunityID: oppID, Code: fmt.Sprintf("P-%06d", n),
			Title: title, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := q.PropCreateVersion(ctx, dbgen.PropCreateVersionParams{ID: mustV7(), ProposalID: id, Number: 1,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = loadProposal(ctx, q, a, id); err != nil {
			return err
		}
		if err := logEvent(ctx, q, oppID, &a.membership, timelineEvent{kind: "proposal_created", refID: &id, label: &out.Code}); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getProposal(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "proposalId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.record.read", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.Proposal
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.read")
		if err != nil {
			return err
		}
		out, err = loadProposal(ctx, q, a, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// createProposalVersion abre um rascunho novo copiando validade, observações e itens da última versão.
func (h *Handlers) createProposalVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "proposalId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.version.create", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.ProposalVersion
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.record.write")
		if err != nil {
			return err
		}
		prop, err := reachProposal(ctx, q, a, id)
		if err != nil {
			return err
		}
		if _, err := q.PropLock(ctx, id); err != nil { // serializa versões novas e aceite da mesma proposta
			return err
		}
		if closedStage(prop.OpportunityStage) {
			return conflictError{"opportunity_closed", "Oportunidade fechada não recebe versão nova"}
		}
		versions, err := q.PropListVersions(ctx, id)
		if err != nil {
			return err
		}
		for _, v := range versions {
			switch v.Status {
			case "draft":
				return conflictError{"draft_exists", "Já existe uma versão em rascunho"}
			case "accepted":
				return conflictError{"proposal_accepted", "Proposta aceita não recebe versão nova"}
			}
		}
		last := versions[len(versions)-1] // toda proposta nasce com a versão 1
		newID := mustV7()
		if err := q.PropCreateVersion(ctx, dbgen.PropCreateVersionParams{ID: newID, ProposalID: id, Number: last.Number + 1,
			ValidUntil: last.ValidUntil, Notes: last.Notes, SubtotalCents: last.SubtotalCents, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := q.PropCopyLines(ctx, dbgen.PropCopyLinesParams{ToVersionID: newID, FromVersionID: last.ID}); err != nil {
			return err
		}
		if out, err = loadVersion(ctx, q, id, last.Number+1); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// reachProposal: a posse vem da oportunidade (H6); fora do alcance → errNotFound.
func reachProposal(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (dbgen.PropGetRow, error) {
	pr, err := q.PropGet(ctx, dbgen.PropGetParams{ID: id, Owner: a.owner()})
	if errors.Is(err, pgx.ErrNoRows) {
		return pr, errNotFound
	}
	return pr, err
}

func loadProposal(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (apitypes.Proposal, error) {
	pr, err := reachProposal(ctx, q, a, id)
	if err != nil {
		return apitypes.Proposal{}, err
	}
	versions, err := q.PropListVersions(ctx, id)
	if err != nil {
		return apitypes.Proposal{}, err
	}
	out := apitypes.Proposal{Id: pr.ID, Code: pr.Code, Title: pr.Title, OpportunityId: pr.OpportunityID,
		OpportunityTitle: pr.OpportunityTitle, CustomerId: pr.CustomerID, CustomerName: pr.CustomerName,
		CreatedAt: pr.CreatedAt, Versions: []apitypes.ProposalVersionSummary{}}
	for _, v := range versions {
		out.Versions = append(out.Versions, apitypes.ProposalVersionSummary{Number: int(v.Number),
			Status: apitypes.ProposalVersionStatus(v.Status), TotalCents: v.TotalCents, ValidUntil: apiDate(v.ValidUntil),
			CreatedAt: v.CreatedAt, SentAt: v.SentAt, AcceptedAt: v.AcceptedAt})
	}
	return out, nil
}
