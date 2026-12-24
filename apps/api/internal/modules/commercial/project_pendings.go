package commercial

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Pendências, protocolos e fatos externos do projeto (docs/adr/0017). Acesso pelo mesmo projAccess dos projetos:
// empresa, vendedor (pela venda, só leitura) ou vínculo ao projeto. As regras também estão em CHECKs no banco
// (migration 00019); aqui elas viram 422 com o campo.

func (h *Handlers) listProjectPendings(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.pending.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectPendingList
	err := h.inProject(r, p, "project.pending.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		items, err := loadPendings(ctx, q, id, nil)
		out.Items = items
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createProjectPending(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectPendingCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.pending.create", ResourceType: "project_pending", ResourceID: &id}
	var out apitypes.ProjectPending
	err := h.inProject(r, p, "project.pending.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		status := "open"
		if req.Status != nil {
			status = string(*req.Status)
		}
		next := req.NextAction
		var due *openapi_types.Date // ausente no JSON vira data zero
		if !req.NextActionDue.IsZero() {
			due = &req.NextActionDue
		}
		in, err := pendingInput(ctx, q, a, pendingFields{title: req.Title, source: string(req.Source), status: status,
			responsible: req.ResponsibleMembershipId, nextAction: &next, nextDue: due, protocol: req.ProtocolNumber})
		if err != nil {
			return err
		}
		if status != "open" && status != "waiting_external" {
			return invalidError{"status", "invalid"}
		}
		if err := q.PendCreate(ctx, dbgen.PendCreateParams{ID: id, ProjectID: projectID, Title: in.title, Source: in.source,
			ResponsibleMembershipID: in.responsible, Status: status, NextAction: in.nextAction, NextActionDue: in.nextDue,
			ProtocolNumber: in.protocol, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = onePending(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateProjectPending(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "pendingId")
	if !ok {
		return
	}
	var req apitypes.ProjectPendingUpdate
	if !decodeFull(w, r, &req, "version", "title", "source", "status", "responsible_membership_id", "next_action",
		"next_action_due", "protocol_number", "resolution_note") {
		return
	}
	ev := audit.Event{Action: "project.pending.update", ResourceType: "project_pending", ResourceID: &id}
	var out apitypes.ProjectPending
	err := h.inProject(r, p, "project.pending.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := q.PendLock(ctx, dbgen.PendLockParams{ProjectID: projectID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "A pendência foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if closedPending(cur.Status) {
			return conflictError{"pending_closed", "Pendência resolvida ou cancelada não pode ser alterada"}
		}
		resp := req.ResponsibleMembershipId
		in, err := pendingInput(ctx, q, a, pendingFields{title: req.Title, source: string(req.Source), status: string(req.Status),
			responsible: &resp, nextAction: req.NextAction, nextDue: req.NextActionDue, protocol: req.ProtocolNumber,
			note: req.ResolutionNote})
		if err != nil {
			return err
		}
		n, err := q.PendUpdate(ctx, dbgen.PendUpdateParams{Title: in.title, Source: in.source,
			ResponsibleMembershipID: in.responsible, Status: in.status, NextAction: in.nextAction, NextActionDue: in.nextDue,
			ProtocolNumber: in.protocol, ResolutionNote: in.note, ID: id, ExpectedVersion: cur.Version})
		if err != nil {
			return err
		}
		if n != 1 {
			return conflictError{"version_conflict", "A pendência foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if out, err = onePending(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listOverdueProjectPendings(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.pending.overdue", ResourceType: "project_pending"}
	out := apitypes.OverduePendingList{Items: []apitypes.OverduePending{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "project.pending.read")
		if err != nil {
			return err
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		owner, member := a.filters()
		rows, err := q.PendOverdue(ctx, dbgen.PendOverdueParams{Today: today, Owner: owner, Member: member})
		for _, x := range rows {
			out.Items = append(out.Items, apitypes.OverduePending{Id: x.ID, Title: x.Title, Status: apitypes.PendingStatus(x.Status),
				NextAction: x.NextAction, NextActionDue: *apiDate(x.NextActionDue), ProtocolNumber: x.ProtocolNumber,
				ResponsibleName: x.ResponsibleName, ProjectId: x.ProjectID, ProjectCode: x.ProjectCode, ProjectName: x.ProjectName})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listProjectFacts(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.fact.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectFactList
	err := h.inProject(r, p, "project.pending.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		items, err := loadFacts(ctx, q, id, nil)
		out.Items = items
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) recordProjectFact(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectFactCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.fact.record", ResourceType: "project_fact", ResourceID: &id}
	var out apitypes.ProjectFact
	err := h.inProject(r, p, "project.fact.record", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if !req.Kind.Valid() {
			return invalidError{"kind", "invalid"}
		}
		src, err := requiredText("evidence_source", req.EvidenceSource, 200)
		if err != nil {
			return err
		}
		proto, err := requiredText("protocol_number", req.ProtocolNumber, 100)
		if err != nil {
			return err
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		if req.OccurredOn.IsZero() {
			return invalidError{"occurred_on", "required"}
		}
		if req.OccurredOn.After(today.Time) {
			return invalidError{"occurred_on", "future"}
		}
		err = q.FactCreate(ctx, dbgen.FactCreateParams{ID: id, ProjectID: projectID, Kind: string(req.Kind),
			OccurredOn: pgtype.Date{Time: req.OccurredOn.Time, Valid: true}, EvidenceSource: src, ProtocolNumber: proto,
			RecordedByMembershipID: a.membership})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "project_facts_one_per_kind" {
			return conflictError{"fact_already_recorded", "Este fato já foi registrado neste projeto"}
		}
		if err != nil {
			return err
		}
		list, err := loadFacts(ctx, q, projectID, &id)
		if err != nil {
			return err
		}
		if len(list) != 1 {
			return errNotFound
		}
		out = list[0]
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// inProject autoriza o código, confere o alcance sobre o projeto (fora dele → 404) e roda fn na transação.
func (h *Handlers) inProject(r *http.Request, p *authn.Principal, code string, id uuid.UUID,
	fn func(context.Context, *dbgen.Queries, projAccess) error) error {
	return database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, code)
		if err != nil {
			return err
		}
		err = reachProject(ctx, q, a, id)
		if errors.Is(err, errNotFound) && a.alsoField {
			a = a.asField()
			err = reachProject(ctx, q, a, id)
		}
		if err != nil {
			return err
		}
		return fn(ctx, q, a)
	})
}

type pendingFields struct {
	title, source, status string
	responsible           *uuid.UUID
	nextAction            *string
	nextDue               *openapi_types.Date
	protocol, note        *string
}

type pendingValues struct {
	title, source, status string
	responsible           uuid.UUID
	nextAction            *string
	nextDue               pgtype.Date
	protocol, note        *string
}

// pendingInput valida a regra de pronto do Release 2: responsável, estado, fonte e próxima ação (com data)
// enquanto a pendência estiver aberta; protocolo quando se espera a distribuidora.
func pendingInput(ctx context.Context, q *dbgen.Queries, a projAccess, f pendingFields) (pendingValues, error) {
	var v pendingValues
	var err error
	if v.title, err = requiredText("title", f.title, 200); err != nil {
		return v, err
	}
	if !apitypes.PendingSource(f.source).Valid() {
		return v, invalidError{"source", "invalid"}
	}
	if !apitypes.PendingStatus(f.status).Valid() {
		return v, invalidError{"status", "invalid"}
	}
	v.source, v.status = f.source, f.status
	if v.nextAction, err = optionalText("next_action", f.nextAction, 300); err != nil {
		return v, err
	}
	if v.protocol, err = optionalText("protocol_number", f.protocol, 100); err != nil {
		return v, err
	}
	if v.note, err = optionalText("resolution_note", f.note, 1000); err != nil {
		return v, err
	}
	v.nextDue = pgDate(f.nextDue)
	if !closedPending(v.status) {
		if v.nextAction == nil {
			return v, invalidError{"next_action", "required"}
		}
		if !v.nextDue.Valid {
			return v, invalidError{"next_action_due", "required"}
		}
	}
	if v.status == "waiting_external" && v.source == "utility" && v.protocol == nil {
		return v, invalidError{"protocol_number", "required"}
	}
	v.responsible = a.membership
	if f.responsible != nil {
		active, err := q.CrmIsActiveMember(ctx, *f.responsible)
		if err != nil {
			return v, err
		}
		if !active {
			return v, invalidError{"responsible_membership_id", "not_active_member"}
		}
		v.responsible = *f.responsible
	}
	return v, nil
}

func closedPending(s string) bool { return s == "resolved" || s == "cancelled" }

func loadPendings(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.ProjectPending, error) {
	today, err := q.TenantToday(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.PendList(ctx, dbgen.PendListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.ProjectPending, 0, len(rows))
	for _, t := range rows {
		overdue := !closedPending(t.Status) && t.NextActionDue.Valid && t.NextActionDue.Time.Before(today.Time)
		out = append(out, apitypes.ProjectPending{Id: t.ID, Title: t.Title, Source: apitypes.PendingSource(t.Source),
			Status: apitypes.PendingStatus(t.Status), ResponsibleMembershipId: t.ResponsibleMembershipID,
			ResponsibleName: t.ResponsibleName, NextAction: t.NextAction, NextActionDue: apiDate(t.NextActionDue),
			ProtocolNumber: t.ProtocolNumber, ResolutionNote: t.ResolutionNote, Overdue: overdue, ClosedAt: t.ClosedAt,
			Version: int(t.Version), CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt})
	}
	return out, nil
}

func onePending(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.ProjectPending, error) {
	list, err := loadPendings(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.ProjectPending{}, err
	}
	if len(list) != 1 {
		return apitypes.ProjectPending{}, errNotFound
	}
	return list[0], nil
}

func loadFacts(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.ProjectFact, error) {
	rows, err := q.FactList(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.ProjectFact, 0, len(rows))
	for _, f := range rows {
		if only != nil && f.ID != *only {
			continue
		}
		out = append(out, apitypes.ProjectFact{Id: f.ID, Kind: apitypes.ProjectFactKind(f.Kind), OccurredOn: *apiDate(f.OccurredOn),
			EvidenceSource: f.EvidenceSource, ProtocolNumber: f.ProtocolNumber, RecordedByName: f.RecordedByName,
			RecordedAt: f.RecordedAt})
	}
	return out, nil
}
