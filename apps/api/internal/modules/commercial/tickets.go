package commercial

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Chamados de pós-venda (docs/adr/0026). Leitura com ticket.record.read, abertura e atualização com
// ticket.record.write, responsável com ticket.record.assign; sempre no alcance do projeto. Cada operação grava
// evento na trilha do chamado (só inclusão) e auditoria. As mesmas regras estão no banco (migration 00028).

func (h *Handlers) listProjectTickets(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.ticket.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.TicketList
	err := h.inProject(r, p, "ticket.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out.Items, err = loadTickets(ctx, q, id, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) getProjectTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := ticketPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.ticket.read", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.read", projectID, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out, err = oneTicket(ctx, q, projectID, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) openProjectTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.TicketCreate
	if !decodeFull(w, r, &req, "title", "description", "opened_via", "priority", "asset_id", "next_action", "next_action_due") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.ticket.open", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		// "portal" só nasce da conta do cliente (ADR 0032); o banco também recusa.
		if !req.OpenedVia.Valid() || req.OpenedVia == apitypes.TicketChannelPortal {
			return invalidError{"opened_via", "invalid"}
		}
		if !req.Priority.Valid() {
			return invalidError{"priority", "invalid"}
		}
		title, desc, err := ticketText(req.Title, req.Description)
		if err != nil {
			return err
		}
		next, err := requiredText("next_action", req.NextAction, 300)
		if err != nil {
			return err
		}
		if req.NextActionDue.IsZero() {
			return invalidError{"next_action_due", "required"}
		}
		if req.AssetId != nil {
			ok, err := q.TicketAssetOK(ctx, dbgen.TicketAssetOKParams{ProjectID: projectID, ID: *req.AssetId})
			if err != nil {
				return err
			}
			if !ok {
				return invalidError{"asset_id", "not_found"}
			}
		}
		if err := q.TicketCreate(ctx, dbgen.TicketCreateParams{ID: id, ProjectID: projectID, AssetID: req.AssetId, Title: title,
			Description: desc, OpenedVia: string(req.OpenedVia), Priority: string(req.Priority), NextAction: &next,
			NextActionDue: pgDate(&req.NextActionDue), CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := logTicketEvent(ctx, q, dbgen.TicketEventParams{ID: mustV7(), TicketID: id, Kind: "opened", ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateProjectTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := ticketPath(w, r)
	if !ok {
		return
	}
	var req apitypes.TicketUpdate
	if !decodeFull(w, r, &req, "version", "title", "description", "priority", "status", "next_action", "next_action_due",
		"resolution", "note") {
		return
	}
	ev := audit.Event{Action: "project.ticket.update", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := lockTicket(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		if cur.Status == "closed" {
			return conflictError{"ticket_closed", "Chamado fechado não pode ser alterado"}
		}
		v, err := ticketUpdateInput(cur, req)
		if err != nil {
			return err
		}
		// Ordem de serviço aberta impede resolver ou fechar (ADR 0027). O chamado já está travado: agendar ao mesmo
		// tempo espera esta transação.
		if string(req.Status) != cur.Status && closedTicket(string(req.Status)) {
			open, err := q.WorkOrdersOpen(ctx, id)
			if err != nil {
				return err
			}
			if open {
				return conflictError{"work_orders_open", "Conclua ou cancele as ordens de serviço antes de resolver o chamado"}
			}
		}
		n, err := q.TicketUpdate(ctx, dbgen.TicketUpdateParams{Title: v.title, Description: v.description,
			Priority: string(req.Priority), Status: string(req.Status), NextAction: v.nextAction, NextActionDue: v.nextDue,
			Resolution: v.resolution, ID: id, ExpectedVersion: cur.Version})
		if err != nil {
			return err
		}
		if n != 1 {
			return ticketVersionConflict
		}
		e := dbgen.TicketEventParams{ID: mustV7(), TicketID: id, Kind: "updated", Note: v.note, ActorMembershipID: a.membership}
		if string(req.Status) != cur.Status {
			to := string(req.Status)
			e.Kind, e.FromStatus, e.ToStatus = "status_changed", &cur.Status, &to
		}
		if err := logTicketEvent(ctx, q, e); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) assignProjectTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := ticketPath(w, r)
	if !ok {
		return
	}
	var req apitypes.TicketAssign
	if !decodeFull(w, r, &req, "version", "membership_id") {
		return
	}
	ev := audit.Event{Action: "project.ticket.assign", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.assign", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := lockTicket(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		// Resolvido ainda aceita responsável: a reabertura exige um (ADR 0026).
		if cur.Status == "closed" {
			return conflictError{"ticket_closed", "Chamado fechado não muda de responsável"}
		}
		member := req.MembershipId
		eligible, err := q.TicketAssigneeEligible(ctx, dbgen.TicketAssigneeEligibleParams{MembershipID: member, ProjectID: projectID})
		if err != nil {
			return err
		}
		if !eligible {
			return invalidError{"membership_id", "not_eligible"}
		}
		n, err := q.TicketAssign(ctx, dbgen.TicketAssignParams{AssigneeMembershipID: &member, ID: id, ExpectedVersion: cur.Version})
		if err != nil {
			return err
		}
		if n != 1 {
			return ticketVersionConflict
		}
		if err := logTicketEvent(ctx, q, dbgen.TicketEventParams{ID: mustV7(), TicketID: id, Kind: "assigned",
			AssigneeMembershipID: &member, ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listActiveTickets(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.ticket.active", ResourceType: "service_ticket"}
	out := apitypes.TicketOverviewList{Items: []apitypes.TicketOverview{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "ticket.record.read")
		if err != nil {
			return err
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		owner, member := a.filters()
		rows, err := q.TicketActive(ctx, dbgen.TicketActiveParams{Owner: owner, Member: member})
		for _, x := range rows {
			out.Items = append(out.Items, apitypes.TicketOverview{Id: x.ID, Title: x.Title,
				Priority: apitypes.TicketPriority(x.Priority), Status: apitypes.TicketStatus(x.Status), NextAction: x.NextAction,
				NextActionDue: apiDate(x.NextActionDue), Overdue: ticketOverdue(x.Status, x.NextActionDue, today),
				AssigneeName: x.AssigneeName, ProjectId: x.ProjectID, ProjectCode: x.ProjectCode, ProjectName: x.ProjectName, AwaitingReply: x.AwaitingReply})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// getTicketRatingSummary: avaliações do atendimento no período (ADR 0041), com o alcance da lista de chamados.
func (h *Handlers) getTicketRatingSummary(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		switch v {
		case "30", "90", "365":
			days, _ = strconv.Atoi(v)
		default:
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "days", Code: "invalid"})
			return
		}
	}
	ev := audit.Event{Action: "project.ticket.ratings", ResourceType: "service_ticket"}
	out := apitypes.TicketRatingSummary{Days: days, ByAssignee: []apitypes.TicketRatingByAssignee{}, Items: []apitypes.TicketRatingItem{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "ticket.record.read")
		if err != nil {
			return err
		}
		owner, member := a.filters()
		scores, err := q.TicketRatingScores(ctx, dbgen.TicketRatingScoresParams{Days: int32(days), Owner: owner, Member: member})
		if err != nil {
			return err
		}
		perScore := map[int]int{}
		total := 0
		for _, x := range scores {
			perScore[int(x.Score)] = int(x.N)
			out.Count += int(x.N)
			total += int(x.Score) * int(x.N)
		}
		for s := 5; s >= 1; s-- {
			out.Scores = append(out.Scores, apitypes.TicketRatingScoreCount{Score: s, Count: perScore[s]})
		}
		if out.Count > 0 {
			avg := ratingAverage(total, out.Count)
			out.Average = &avg
		}
		groups, err := q.TicketRatingByAssignee(ctx, dbgen.TicketRatingByAssigneeParams{Days: int32(days), Owner: owner, Member: member})
		if err != nil {
			return err
		}
		for _, g := range groups {
			out.ByAssignee = append(out.ByAssignee, apitypes.TicketRatingByAssignee{AssigneeName: g.AssigneeName,
				Count: int(g.N), Average: ratingAverage(int(g.Total), int(g.N))})
		}
		items, err := q.TicketRatingRecent(ctx, dbgen.TicketRatingRecentParams{Days: int32(days), Owner: owner, Member: member})
		for _, x := range items {
			out.Items = append(out.Items, apitypes.TicketRatingItem{TicketId: x.TicketID, Title: x.Title, ProjectId: x.ProjectID,
				ProjectCode: x.ProjectCode, ProjectName: x.ProjectName, AssigneeName: x.AssigneeName, Score: int(x.Score),
				Comment: x.Comment, CreatedAt: x.CreatedAt, ResolvedAt: x.ResolvedAt})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// ratingAverage: média com uma casa decimal.
func ratingAverage(total, n int) float32 {
	return float32(math.Round(float64(total)*10/float64(n)) / 10)
}

var ticketVersionConflict = conflictError{"version_conflict", "O chamado foi alterado por outra pessoa. Recarregue e tente de novo."}

func ticketPath(w http.ResponseWriter, r *http.Request) (projectID, id uuid.UUID, ok bool) {
	if projectID, ok = pathUUID(w, r, "projectId"); !ok {
		return
	}
	id, ok = pathUUID(w, r, "ticketId")
	return
}

func lockTicket(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID, version int) (dbgen.TicketLockRow, error) {
	cur, err := q.TicketLock(ctx, dbgen.TicketLockParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return cur, errNotFound
	}
	if err != nil {
		return cur, err
	}
	if int(cur.Version) != version {
		return cur, ticketVersionConflict
	}
	return cur, nil
}

func ticketText(title, description string) (string, string, error) {
	t, err := requiredText("title", title, 200)
	if err != nil {
		return "", "", err
	}
	d, err := requiredText("description", description, 2000)
	return t, d, err
}

// Estados da §11.4. Desvios do ADR 0026: qualquer estado ativo pode ir a resolvido (chamado inválido é resolvido com
// o motivo), e resolvido pode voltar a "em atendimento" (reabertura). Fechado é definitivo.
var ticketWork = []string{"waiting_customer", "waiting_part", "in_progress"}

var ticketNext = map[string][]string{
	"open":             {"triaged", "resolved"},
	"triaged":          {"assigned", "resolved"},
	"assigned":         append(append([]string{}, ticketWork...), "resolved"),
	"waiting_customer": append(append([]string{}, ticketWork...), "resolved"),
	"waiting_part":     append(append([]string{}, ticketWork...), "resolved"),
	"in_progress":      append(append([]string{}, ticketWork...), "resolved"),
	"resolved":         {"closed", "in_progress"},
}

func canMoveTicket(from, to string) bool {
	for _, s := range ticketNext[from] {
		if s == to {
			return true
		}
	}
	return false
}

func closedTicket(s string) bool { return s == "resolved" || s == "closed" }

func needsAssignee(s string) bool { return s != "open" && s != "triaged" }

type ticketValues struct {
	title, description           string
	nextAction, resolution, note *string
	nextDue                      pgtype.Date
}

// ticketUpdateInput valida o estado completo: transição permitida, responsável do "atribuído" em diante, próxima ação
// com data enquanto ativo e resolução quando resolvido ou fechado.
func ticketUpdateInput(cur dbgen.TicketLockRow, req apitypes.TicketUpdate) (ticketValues, error) {
	var v ticketValues
	var err error
	if v.title, v.description, err = ticketText(req.Title, req.Description); err != nil {
		return v, err
	}
	if cur.OpenedVia == string(apitypes.TicketChannelPortal) && (v.title != cur.Title || v.description != cur.Description) {
		return v, invalidError{"title", "customer_text"}
	}
	if !req.Priority.Valid() {
		return v, invalidError{"priority", "invalid"}
	}
	to := string(req.Status)
	if !req.Status.Valid() {
		return v, invalidError{"status", "invalid"}
	}
	if to != cur.Status && !canMoveTicket(cur.Status, to) {
		return v, invalidError{"status", "invalid_transition"}
	}
	if needsAssignee(to) && cur.AssigneeMembershipID == nil {
		return v, invalidError{"assignee", "required"}
	}
	if v.note, err = optionalText("note", req.Note, 1000); err != nil {
		return v, err
	}
	if closedTicket(to) {
		if v.resolution, err = optionalText("resolution", req.Resolution, 1000); err != nil {
			return v, err
		}
		if v.resolution == nil {
			return v, invalidError{"resolution", "required"}
		}
		return v, nil
	}
	if v.nextAction, err = optionalText("next_action", req.NextAction, 300); err != nil {
		return v, err
	}
	if v.nextAction == nil {
		return v, invalidError{"next_action", "required"}
	}
	if v.nextDue = pgDate(req.NextActionDue); !v.nextDue.Valid {
		return v, invalidError{"next_action_due", "required"}
	}
	return v, nil
}

func ticketOverdue(status string, due, today pgtype.Date) bool {
	return !closedTicket(status) && due.Valid && due.Time.Before(today.Time)
}

func loadTickets(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.Ticket, error) {
	today, err := q.TenantToday(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.TicketList(ctx, dbgen.TicketListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.Ticket, 0, len(rows))
	for _, t := range rows {
		x := apitypes.Ticket{Id: t.ID, ProjectId: t.ProjectID, Title: t.Title, Description: t.Description,
			OpenedVia: apitypes.TicketChannel(t.OpenedVia), Priority: apitypes.TicketPriority(t.Priority),
			Status: apitypes.TicketStatus(t.Status), AssigneeMembershipId: t.AssigneeMembershipID, AssigneeName: t.AssigneeName,
			NextAction: t.NextAction, NextActionDue: apiDate(t.NextActionDue), Overdue: ticketOverdue(t.Status, t.NextActionDue, today),
			Resolution: t.Resolution, ResolvedAt: t.ResolvedAt, ClosedAt: t.ClosedAt, Version: int(t.Version),
			CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Events: []apitypes.TicketEvent{},
			Messages: []apitypes.TicketMessage{}, Photos: []apitypes.TicketPhoto{},
			CustomerRating: ratingOut(t.RatingScore, t.RatingComment, t.RatingCreatedAt, t.RatingResolvedAt)}
		if x.WorkOrders, err = loadWorkOrders(ctx, q, t.ID); err != nil {
			return nil, err
		}
		if t.AssetID != nil && t.AssetKind != nil && t.AssetManufacturer != nil && t.AssetSerial != nil {
			x.Asset = &apitypes.TicketAsset{Id: *t.AssetID, Kind: apitypes.AssetKind(*t.AssetKind),
				Manufacturer: *t.AssetManufacturer, Serial: *t.AssetSerial}
		}
		evs, err := q.TicketEvents(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range evs {
			ev := apitypes.TicketEvent{Kind: apitypes.TicketEventKind(e.Kind), AssigneeName: e.AssigneeName, Note: e.Note,
				ActorName: e.ActorName, OccurredAt: e.OccurredAt, WorkOrderId: e.WorkOrderID}
			// A trilha guarda em from/to os estados do chamado ou, nos eventos de ordem de serviço, os da ordem.
			if e.WorkOrderID != nil {
				ev.WorkOrderFrom, ev.WorkOrderTo = (*apitypes.WorkOrderStatus)(e.FromStatus), (*apitypes.WorkOrderStatus)(e.ToStatus)
			} else {
				ev.FromStatus, ev.ToStatus = (*apitypes.TicketStatus)(e.FromStatus), (*apitypes.TicketStatus)(e.ToStatus)
			}
			x.Events = append(x.Events, ev)
		}
		if t.OpenedVia == string(apitypes.TicketChannelPortal) {
			if x.Photos, err = ticketPhotos(ctx, q, t.ID); err != nil {
				return nil, err
			}
			msgs, err := q.TicketMessages(ctx, t.ID)
			if err != nil {
				return nil, err
			}
			for _, m := range msgs {
				x.Messages = append(x.Messages, apitypes.TicketMessage{Id: m.ID, FromCustomer: m.FromCustomer,
					AuthorName: m.AuthorName, Body: m.Body, CreatedAt: m.CreatedAt})
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func oneTicket(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.Ticket, error) {
	list, err := loadTickets(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.Ticket{}, err
	}
	if len(list) != 1 {
		return apitypes.Ticket{}, errNotFound
	}
	return list[0], nil
}
