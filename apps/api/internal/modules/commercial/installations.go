package commercial

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Instalação, equipe e agenda (docs/adr/0023). Leitura no alcance do projeto (project.record.read); escrita com
// project.installation.write; conclusão sem checklist concluído só pela exceção (project.installation.exception,
// escopo de empresa), com motivo e auditoria própria (invariante 6).

// installationNext: transições permitidas pela API (o banco confere as mesmas).
var installationNext = map[string][]string{
	"planned":          {"team_confirmed", "cancelled"},
	"team_confirmed":   {"material_checked", "cancelled"},
	"material_checked": {"in_field", "cancelled"},
	"in_field":         {"blocked", "completed", "cancelled"},
	"blocked":          {"in_field", "completed", "cancelled"},
}

func canMove(from, to string) bool {
	for _, s := range installationNext[from] {
		if s == to {
			return true
		}
	}
	return false
}

func (h *Handlers) listInstallations(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.installation.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.InstallationList
	err := h.inProject(r, p, "project.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out.Items, err = loadInstallations(ctx, q, id, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) planInstallation(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.installation.plan", ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		active, err := q.InstHasActive(ctx, projectID)
		if err != nil {
			return err
		}
		if active {
			return conflictError{"installation_active", "Este projeto já tem uma instalação em andamento."}
		}
		if err := q.InstCreate(ctx, dbgen.InstCreateParams{ID: id, ProjectID: projectID, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateInstallation(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := installationPath(w, r)
	if !ok {
		return
	}
	var req apitypes.InstallationUpdate
	if !decodeFull(w, r, &req, "version", "status", "blocked_reason", "cancel_reason") {
		return
	}
	ev := audit.Event{Action: "project.installation.update", ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := lockInstallation(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		to := string(req.Status)
		if !req.Status.Valid() || !canMove(cur.Status, to) {
			return conflictError{"invalid_transition", "Esta mudança de estado não é permitida para a instalação."}
		}
		params := dbgen.InstSetStatusParams{Status: to, Actor: a.membership, ID: id, ExpectedVersion: cur.Version}
		switch to {
		case "team_confirmed":
			n, err := q.InstTeamCount(ctx, id)
			if err != nil {
				return err
			}
			if n == 0 {
				return invalidError{"team", "empty"}
			}
		case "blocked":
			if params.BlockedReason, err = optionalText("blocked_reason", req.BlockedReason, 500); err != nil {
				return err
			}
			if params.BlockedReason == nil {
				return invalidError{"blocked_reason", "required"}
			}
		case "cancelled":
			if params.CancelReason, err = optionalText("cancel_reason", req.CancelReason, 500); err != nil {
				return err
			}
			if params.CancelReason == nil {
				return invalidError{"cancel_reason", "required"}
			}
			m := a.membership
			if _, err := q.InstCancelOpenChecklists(ctx, dbgen.InstCancelOpenChecklistsParams{ClosedByMembershipID: &m, InstallationID: &id}); err != nil {
				return err
			}
		case "completed":
			c, err := q.InstChecklistCounts(ctx, &id)
			if err != nil {
				return err
			}
			if c.Open > 0 {
				return conflictError{"checklist_incomplete", "Conclua os checklists ligados à instalação antes de concluí-la."}
			}
			if c.Completed == 0 {
				return conflictError{"checklist_missing", "Sem checklist concluído ligado, a instalação só pode ser concluída por exceção autorizada."}
			}
		}
		if err := setInstallationStatus(ctx, q, params); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) completeInstallationWithException(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := installationPath(w, r)
	if !ok {
		return
	}
	var req apitypes.InstallationException
	if !decodeFull(w, r, &req, "version", "reason") {
		return
	}
	ev := audit.Event{Action: "project.installation.exception", ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.exception", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if a.scope != authorization.ScopeTenant {
			return errDenied
		}
		cur, err := lockInstallation(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		if cur.Status != "in_field" && cur.Status != "blocked" {
			return conflictError{"invalid_transition", "A exceção só vale para instalação em campo ou bloqueada."}
		}
		reason, err := requiredText("reason", req.Reason, 1000)
		if err != nil {
			return err
		}
		if utf8.RuneCountInString(reason) < 10 {
			return invalidError{"reason", "length"}
		}
		m := a.membership
		if _, err := q.InstCancelOpenChecklists(ctx, dbgen.InstCancelOpenChecklistsParams{ClosedByMembershipID: &m, InstallationID: &id}); err != nil {
			return err
		}
		if err := setInstallationStatus(ctx, q, dbgen.InstSetStatusParams{Status: "completed", Actor: a.membership, ExceptionReason: &reason,
			ID: id, ExpectedVersion: cur.Version}); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) assignInstallationMember(w http.ResponseWriter, r *http.Request) {
	h.changeTeam(w, r, true)
}

func (h *Handlers) unassignInstallationMember(w http.ResponseWriter, r *http.Request) {
	h.changeTeam(w, r, false)
}

func (h *Handlers) changeTeam(w http.ResponseWriter, r *http.Request, add bool) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := installationPath(w, r)
	if !ok {
		return
	}
	member, ok := pathUUID(w, r, "membershipId")
	if !ok {
		return
	}
	action := "project.installation.unassign"
	if add {
		action = "project.installation.assign"
	}
	ev := audit.Event{Action: action, ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if _, err := lockActiveInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		if add {
			isMember, err := q.InstIsProjectMember(ctx, dbgen.InstIsProjectMemberParams{ProjectID: projectID, MembershipID: member})
			if err != nil {
				return err
			}
			if !isMember {
				return invalidError{"membership_id", "not_project_member"}
			}
			if _, err := q.InstAssign(ctx, dbgen.InstAssignParams{InstallationID: id, MembershipID: member, CreatedByMembershipID: a.membership}); err != nil {
				return err
			}
		} else {
			cur, err := q.InstLock(ctx, dbgen.InstLockParams{ProjectID: projectID, ID: id})
			if err != nil {
				return err
			}
			if cur.Status != "planned" {
				n, err := q.InstTeamCount(ctx, id)
				if err != nil {
					return err
				}
				if n <= 1 {
					return conflictError{"team_empty", "Equipe confirmada não pode ficar vazia."}
				}
			}
			n, err := q.InstUnassign(ctx, dbgen.InstUnassignParams{InstallationID: id, MembershipID: member})
			if err != nil {
				return err
			}
			if n == 0 {
				return errNotFound
			}
		}
		var err error
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) addInstallationVisit(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := installationPath(w, r)
	if !ok {
		return
	}
	var req apitypes.InstallationVisitCreate
	if !decodeFull(w, r, &req, "visit_date", "period", "notes") {
		return
	}
	ev := audit.Event{Action: "project.installation.visit_add", ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if _, err := lockActiveInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		if req.VisitDate.IsZero() {
			return invalidError{"visit_date", "required"}
		}
		if !req.Period.Valid() {
			return invalidError{"period", "invalid"}
		}
		notes, err := optionalText("notes", req.Notes, 500)
		if err != nil {
			return err
		}
		err = q.InstAddVisit(ctx, dbgen.InstAddVisitParams{ID: mustV7(), InstallationID: id,
			VisitDate: pgtype.Date{Time: req.VisitDate.Time, Valid: true}, Period: string(req.Period), Notes: notes,
			CreatedByMembershipID: a.membership})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "installation_visits_slot_uq" {
			return conflictError{"visit_taken", "Este dia e período já estão na agenda da instalação."}
		}
		if err != nil {
			return err
		}
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) removeInstallationVisit(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := installationPath(w, r)
	if !ok {
		return
	}
	visit, ok := pathUUID(w, r, "visitId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.installation.visit_remove", ResourceType: "installation", ResourceID: &id}
	var out apitypes.Installation
	err := h.inProject(r, p, "project.installation.write", projectID, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		if _, err := lockActiveInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		n, err := q.InstRemoveVisit(ctx, dbgen.InstRemoveVisitParams{InstallationID: id, ID: visit})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		if out, err = oneInstallation(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// getAgenda: dias de campo das instalações em andamento, vistorias agendadas (ADR 0051) e visitas de pós-venda abertas
// (ADR 0045), no alcance de quem pede. Sem ticket.record.read, as visitas de pós-venda não vêm.
func (h *Handlers) getAgenda(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 92 {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "days", Code: "invalid"})
			return
		}
		days = n
	}
	var from *time.Time
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "from", Code: "invalid"})
			return
		}
		from = &t
	}
	ev := audit.Event{Action: "project.agenda.read", ResourceType: "installation"}
	out := apitypes.Agenda{Items: []apitypes.AgendaEntry{}, WorkOrders: []apitypes.AgendaWorkOrder{}, Surveys: []apitypes.AgendaSurvey{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "project.record.read")
		if err != nil {
			return err
		}
		start := time.Time{}
		if from != nil {
			start = *from
		} else {
			today, err := q.TenantToday(ctx)
			if err != nil {
				return err
			}
			start = today.Time
		}
		end := start.AddDate(0, 0, days-1)
		out.From, out.To = openapi_types.Date{Time: start}, openapi_types.Date{Time: end}
		owner, member := a.filters()
		rows, err := q.InstAgenda(ctx, dbgen.InstAgendaParams{FromDate: pgtype.Date{Time: start, Valid: true},
			ToDate: pgtype.Date{Time: end, Valid: true}, Owner: owner, Member: member})
		if err != nil {
			return err
		}
		team, err := agendaTeams(ctx, q, rows)
		if err != nil {
			return err
		}
		for _, v := range rows {
			people := team[v.InstallationID]
			if people == nil {
				people = []apitypes.AgendaPerson{}
			}
			out.Items = append(out.Items, apitypes.AgendaEntry{VisitId: v.ID, VisitDate: openapi_types.Date{Time: v.VisitDate.Time},
				Period: apitypes.VisitPeriod(v.Period), Notes: v.Notes, InstallationId: v.InstallationID,
				InstallationStatus: apitypes.InstallationStatus(v.InstallationStatus), ProjectId: v.ProjectID,
				ProjectCode: v.ProjectCode, ProjectName: v.ProjectName, Team: people})
		}
		surveys, err := q.SurveyAgenda(ctx, dbgen.SurveyAgendaParams{FromDate: pgtype.Date{Time: start, Valid: true},
			ToDate: pgtype.Date{Time: end, Valid: true}, Owner: owner, Member: member})
		if err != nil {
			return err
		}
		for _, v := range surveys {
			out.Surveys = append(out.Surveys, apitypes.AgendaSurvey{Id: v.ID, ScheduledFor: openapi_types.Date{Time: v.ScheduledFor.Time},
				Assignee:  apitypes.AgendaPerson{MembershipId: v.AssigneeMembershipID, Name: v.AssigneeName},
				ProjectId: v.ProjectID, ProjectCode: v.ProjectCode, ProjectName: v.ProjectName})
		}
		out.WorkOrders, err = agendaWorkOrders(ctx, q, start, end)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// agendaTeams: equipe de cada instalação da agenda.
func agendaTeams(ctx context.Context, q *dbgen.Queries, rows []dbgen.InstAgendaRow) (map[uuid.UUID][]apitypes.AgendaPerson, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, v := range rows {
		ids = append(ids, v.InstallationID)
	}
	people, err := q.InstAgendaTeam(ctx, ids)
	out := map[uuid.UUID][]apitypes.AgendaPerson{}
	for _, x := range people {
		out[x.InstallationID] = append(out[x.InstallationID], apitypes.AgendaPerson{MembershipId: x.MembershipID, Name: x.DisplayName})
	}
	return out, err
}

// agendaWorkOrders: visitas de pós-venda abertas, com o alcance de ticket.record.read (que pode ser menor que o de
// project.record.read). Quem não vê chamados recebe a lista vazia.
func agendaWorkOrders(ctx context.Context, q *dbgen.Queries, start, end time.Time) ([]apitypes.AgendaWorkOrder, error) {
	out := []apitypes.AgendaWorkOrder{}
	a, err := authorizeProject(ctx, q, "ticket.record.read")
	if errors.Is(err, errDenied) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	owner, member := a.filters()
	rows, err := q.WorkOrderAgenda(ctx, dbgen.WorkOrderAgendaParams{FromDate: pgtype.Date{Time: start, Valid: true},
		ToDate: pgtype.Date{Time: end, Valid: true}, Owner: owner, Member: member})
	for _, w := range rows {
		out = append(out, apitypes.AgendaWorkOrder{Id: w.ID, ScheduledDate: openapi_types.Date{Time: w.ScheduledDate.Time},
			Period: apitypes.VisitPeriod(w.Period), Status: apitypes.WorkOrderStatus(w.Status), Description: w.Description,
			Technician: apitypes.AgendaPerson{MembershipId: w.TechnicianMembershipID, Name: w.TechnicianName},
			TicketId:   w.TicketID, TicketTitle: w.TicketTitle, ProjectId: w.ProjectID, ProjectCode: w.ProjectCode, ProjectName: w.ProjectName})
	}
	return out, err
}

// setInstallationStatus grava o novo estado; versão mudou no meio → 409.
func setInstallationStatus(ctx context.Context, q *dbgen.Queries, params dbgen.InstSetStatusParams) error {
	n, err := q.InstSetStatus(ctx, params)
	if err != nil {
		return err
	}
	if n != 1 {
		return conflictError{"version_conflict", "A instalação foi alterada por outra pessoa. Recarregue e tente de novo."}
	}
	return nil
}

func lockInstallation(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID, version int) (dbgen.InstLockRow, error) {
	cur, err := lockActiveInstallation(ctx, q, projectID, id)
	if err != nil {
		return cur, err
	}
	if int(cur.Version) != version {
		return cur, conflictError{"version_conflict", "A instalação foi alterada por outra pessoa. Recarregue e tente de novo."}
	}
	return cur, nil
}

func lockActiveInstallation(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (dbgen.InstLockRow, error) {
	cur, err := q.InstLock(ctx, dbgen.InstLockParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return cur, errNotFound
	}
	if err != nil {
		return cur, err
	}
	if cur.Status == "completed" || cur.Status == "cancelled" {
		return cur, conflictError{"installation_closed", "Esta instalação já foi concluída ou cancelada e não muda mais."}
	}
	return cur, nil
}

func installationPath(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok := pathUUID(w, r, "installationId")
	return projectID, id, ok
}

func oneInstallation(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.Installation, error) {
	list, err := loadInstallations(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.Installation{}, err
	}
	if len(list) != 1 {
		return apitypes.Installation{}, errNotFound
	}
	return list[0], nil
}

func loadInstallations(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.Installation, error) {
	rows, err := q.InstList(ctx, dbgen.InstListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.Installation, 0, len(rows))
	for _, i := range rows {
		team, err := q.InstTeam(ctx, i.ID)
		if err != nil {
			return nil, err
		}
		visits, err := q.InstVisits(ctx, i.ID)
		if err != nil {
			return nil, err
		}
		id := i.ID
		counts, err := q.InstChecklistCounts(ctx, &id)
		if err != nil {
			return nil, err
		}
		dto := apitypes.Installation{Id: i.ID, Status: apitypes.InstallationStatus(i.Status), BlockedReason: i.BlockedReason,
			MaterialsCheckedAt: i.MaterialsCheckedAt, MaterialsCheckedByName: i.MaterialsCheckedByName, CompletedAt: i.CompletedAt,
			CompletedByName: i.CompletedByName, ExceptionReason: i.ExceptionReason, CancelReason: i.CancelReason,
			Version: int(i.Version), CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
			Team: make([]apitypes.InstallationMember, 0, len(team)), Visits: make([]apitypes.InstallationVisit, 0, len(visits)),
			ChecklistsOpen: int(counts.Open), ChecklistsCompleted: int(counts.Completed)}
		for _, m := range team {
			dto.Team = append(dto.Team, apitypes.InstallationMember{MembershipId: m.MembershipID, DisplayName: m.DisplayName})
		}
		for _, v := range visits {
			dto.Visits = append(dto.Visits, apitypes.InstallationVisit{Id: v.ID, VisitDate: openapi_types.Date{Time: v.VisitDate.Time},
				Period: apitypes.VisitPeriod(v.Period), Notes: v.Notes})
		}
		out = append(out, dto)
	}
	return out, nil
}
