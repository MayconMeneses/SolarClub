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

// acceptProposalVersion registra o aceite e cria o projeto na mesma transação (ADR 0011 H12): versão aceita,
// oportunidade ganha, projeto com cópia dos itens e do total, auditoria e outbox. Idempotente por versão.
func (h *Handlers) acceptProposalVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := versionPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "proposal.acceptance.record", ResourceType: "proposal", ResourceID: &id}
	var out apitypes.Project
	status := http.StatusCreated
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "proposal.acceptance.record")
		if err != nil {
			return err
		}
		prop, err := reachProposal(ctx, q, a, id)
		if err != nil {
			return err
		}
		// Bloqueios na mesma ordem das versões novas (proposta → versão → oportunidade): aceites simultâneos
		// esperam um pelo outro e o segundo encontra a versão já aceita.
		if _, err := q.PropLock(ctx, id); err != nil {
			return err
		}
		v, err := q.PropLockVersion(ctx, dbgen.PropLockVersionParams{ProposalID: id, Number: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if v.Status == "accepted" {
			projectID, err := q.PrjIDByVersion(ctx, v.ID)
			if err != nil {
				return err
			}
			status = http.StatusOK
			out, err = loadProject(ctx, q, a.owner(), nil, false, projectID)
			return err
		}
		if v.Status != "sent" {
			return conflictError{"version_not_sent", "Só versão enviada pode ser aceita"}
		}
		opp, err := q.CrmLockOpportunity(ctx, dbgen.CrmLockOpportunityParams{ID: prop.OpportunityID})
		if err != nil {
			return err
		}
		if closedStage(opp.Stage) {
			return conflictError{"opportunity_closed", "A oportunidade já está fechada"}
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		if v.ValidUntil.Time.Before(today.Time) {
			return conflictError{"proposal_expired", "A validade desta versão já venceu. Envie uma versão nova."}
		}
		projectID, err := createProject(ctx, q, a, prop, v)
		if err != nil {
			return err
		}
		if out, err = loadProject(ctx, q, a.owner(), nil, false, projectID); err != nil {
			return err
		}
		label := fmt.Sprintf("%s v%d", prop.Code, v.Number)
		if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "proposal_accepted", refID: &prop.ID, label: &label}); err != nil {
			return err
		}
		if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "project_created", refID: &projectID, label: &out.Code}); err != nil {
			return err
		}
		if err := success(ctx, q, p, ev); err != nil {
			return err
		}
		return success(ctx, q, p, audit.Event{Action: "project.record.create", ResourceType: "project", ResourceID: &projectID})
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, status, out) })
}

func createProject(ctx context.Context, q *dbgen.Queries, a access, prop dbgen.PropGetRow, v dbgen.PropLockVersionRow) (uuid.UUID, error) {
	if err := q.PropAccept(ctx, v.ID); err != nil {
		return uuid.Nil, err
	}
	if err := q.CrmMarkWon(ctx, prop.OpportunityID); err != nil {
		return uuid.Nil, err
	}
	won := "won"
	if err := logEvent(ctx, q, prop.OpportunityID, &a.membership, timelineEvent{kind: "stage_changed", from: &prop.OpportunityStage, to: &won}); err != nil {
		return uuid.Nil, err
	}
	n, err := q.NextCounter(ctx, "project")
	if err != nil {
		return uuid.Nil, err
	}
	projectID := mustV7()
	if err := q.PrjCreate(ctx, dbgen.PrjCreateParams{ID: projectID, Code: fmt.Sprintf("PRJ-%06d", n), Name: prop.OpportunityTitle,
		CustomerID: prop.CustomerID, OpportunityID: prop.OpportunityID, ProposalID: prop.ID, ProposalVersionID: v.ID,
		TotalCents: v.TotalCents, CreatedByMembershipID: a.membership}); err != nil {
		return uuid.Nil, err
	}
	if err := q.PrjCopyItems(ctx, dbgen.PrjCopyItemsParams{ProjectID: projectID, VersionID: v.ID}); err != nil {
		return uuid.Nil, err
	}
	// Aviso para integrações futuras; não vai para o SSE nesta fase (ADR 0011: filtro só por permissão).
	_, err = q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: mustV7(), EventType: "project.created",
		AggregateType: "project", AggregateID: projectID, Payload: []byte(`{}`)})
	if err != nil {
		return uuid.Nil, err
	}
	return projectID, notifyPortal(ctx, q, prop.CustomerID)
}
