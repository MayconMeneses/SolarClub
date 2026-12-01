package commercial

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/httpserver"
)

// Site/unidade consumidora e vistoria do projeto (docs/adr/0019). Leitura no alcance do projeto
// (project.record.read); escrita com project.site.write / project.survey.write. O site é cadastro do cliente: só o
// nome do local é obrigatório; o que não foi informado fica null (nunca zero).

func (h *Handlers) getProjectSite(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.site.read", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectSiteState
	err := h.inProject(r, p, "project.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		s, err := q.SiteOfProject(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		dto := siteDTO(s)
		out.Site = &dto
		return nil
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) saveProjectSite(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectSiteInput
	if !decodeFull(w, r, &req, "version", "label", "address", "utility_name", "uc_number", "tariff_class",
		"connection_type", "avg_monthly_kwh") {
		return
	}
	ev := audit.Event{Action: "project.site.save", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectSite
	err := h.inProject(r, p, "project.site.write", id, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		v, err := siteInput(req)
		if err != nil {
			return err
		}
		if req.Version == nil {
			if _, err := q.SiteLockOfProject(ctx, id); err == nil {
				return conflictError{"site_exists", "Este projeto já tem site. Recarregue para editar."}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			customer, err := q.ProjectCustomer(ctx, id)
			if err != nil {
				return err
			}
			siteID := mustV7()
			v.ID, v.CustomerID, v.CreatedByMembershipID = siteID, customer, a.membership
			if err := q.SiteCreate(ctx, v); err != nil {
				return err
			}
			if err := q.SiteLinkProject(ctx, dbgen.SiteLinkProjectParams{ProjectID: id, SiteID: siteID}); err != nil {
				return err
			}
		} else {
			cur, err := q.SiteLockOfProject(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return errNotFound
			}
			if err != nil {
				return err
			}
			if int(cur.Version) != *req.Version {
				return conflictError{"version_conflict", "O site foi alterado por outra pessoa. Recarregue e tente de novo."}
			}
			n, err := q.SiteUpdate(ctx, dbgen.SiteUpdateParams{Label: v.Label, Address: v.Address, UtilityName: v.UtilityName,
				UcNumber: v.UcNumber, TariffClass: v.TariffClass, ConnectionType: v.ConnectionType, AvgMonthlyKwh: v.AvgMonthlyKwh,
				ID: cur.ID, ExpectedVersion: cur.Version})
			if err != nil {
				return err
			}
			if n != 1 {
				return conflictError{"version_conflict", "O site foi alterado por outra pessoa. Recarregue e tente de novo."}
			}
		}
		s, err := q.SiteOfProject(ctx, id)
		if err != nil {
			return err
		}
		out = siteDTO(s)
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func siteInput(req apitypes.ProjectSiteInput) (dbgen.SiteCreateParams, error) {
	var v dbgen.SiteCreateParams
	var err error
	if v.Label, err = requiredText("label", req.Label, 120); err != nil {
		return v, err
	}
	if v.Address, err = optionalText("address", req.Address, 300); err != nil {
		return v, err
	}
	if v.UtilityName, err = optionalText("utility_name", req.UtilityName, 120); err != nil {
		return v, err
	}
	if v.UcNumber, err = optionalText("uc_number", req.UcNumber, 40); err != nil {
		return v, err
	}
	if req.TariffClass != nil {
		if !apitypes.TariffClass(*req.TariffClass).Valid() {
			return v, invalidError{"tariff_class", "invalid"}
		}
		v.TariffClass = ptr(string(*req.TariffClass))
	}
	if req.ConnectionType != nil {
		if !apitypes.ConnectionType(*req.ConnectionType).Valid() {
			return v, invalidError{"connection_type", "invalid"}
		}
		v.ConnectionType = ptr(string(*req.ConnectionType))
	}
	if req.AvgMonthlyKwh != nil {
		if *req.AvgMonthlyKwh < 1 || *req.AvgMonthlyKwh > 10_000_000 {
			return v, invalidError{"avg_monthly_kwh", "out_of_range"}
		}
		v.AvgMonthlyKwh = ptr(int32(*req.AvgMonthlyKwh))
	}
	return v, nil
}

func siteDTO(s dbgen.SiteOfProjectRow) apitypes.ProjectSite {
	out := apitypes.ProjectSite{Id: s.ID, Label: s.Label, Address: s.Address, UtilityName: s.UtilityName, UcNumber: s.UcNumber,
		Version: int(s.Version), UpdatedAt: s.UpdatedAt}
	if s.TariffClass != nil {
		out.TariffClass = ptr(apitypes.TariffClass(*s.TariffClass))
	}
	if s.ConnectionType != nil {
		out.ConnectionType = ptr(apitypes.ConnectionType(*s.ConnectionType))
	}
	if s.AvgMonthlyKwh != nil {
		out.AvgMonthlyKwh = ptr(int(*s.AvgMonthlyKwh))
	}
	return out
}

func (h *Handlers) listSiteSurveys(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.survey.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.SiteSurveyList
	err := h.inProject(r, p, "project.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		items, err := loadSurveys(ctx, q, id, nil)
		out.Items = items
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) scheduleSiteSurvey(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.SiteSurveyCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.survey.schedule", ResourceType: "site_survey", ResourceID: &id}
	var out apitypes.SiteSurvey
	err := h.inProject(r, p, "project.survey.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if req.ScheduledFor.IsZero() {
			return invalidError{"scheduled_for", "required"}
		}
		assignee, err := surveyAssignee(ctx, q, a, req.AssigneeMembershipId)
		if err != nil {
			return err
		}
		if err := q.SurveyCreate(ctx, dbgen.SurveyCreateParams{ID: id, ProjectID: projectID,
			ScheduledFor: pgtype.Date{Time: req.ScheduledFor.Time, Valid: true}, AssigneeMembershipID: assignee,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneSurvey(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) updateSiteSurvey(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "surveyId")
	if !ok {
		return
	}
	var req apitypes.SiteSurveyUpdate
	if !decodeFull(w, r, &req, "version", "status", "scheduled_for", "assignee_membership_id", "performed_on", "roof_type",
		"usable_area_m2", "shading_notes", "findings", "cancel_reason") {
		return
	}
	ev := audit.Event{Action: "project.survey.update", ResourceType: "site_survey", ResourceID: &id}
	var out apitypes.SiteSurvey
	err := h.inProject(r, p, "project.survey.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := q.SurveyLock(ctx, dbgen.SurveyLockParams{ProjectID: projectID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "A vistoria foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if cur.Status != "scheduled" {
			return conflictError{"survey_closed", "Vistoria realizada ou cancelada não pode ser alterada"}
		}
		params, err := surveyChanges(ctx, q, a, req)
		if err != nil {
			return err
		}
		// Checklist ligado (ADR 0022): realizada exige o checklist concluído; cancelar a vistoria cancela o checklist aberto.
		switch params.Status {
		case "done":
			open, err := q.PchkOpenOfSurvey(ctx, &id)
			if err != nil {
				return err
			}
			if open > 0 {
				return conflictError{"checklist_incomplete", "Conclua o checklist ligado a esta vistoria antes de registrá-la como realizada."}
			}
		case "cancelled":
			m := a.membership
			if _, err := q.PchkCancelOpenOfSurvey(ctx, dbgen.PchkCancelOpenOfSurveyParams{ClosedByMembershipID: &m, SurveyID: &id}); err != nil {
				return err
			}
		}
		params.ID, params.ExpectedVersion = id, cur.Version
		n, err := q.SurveyUpdate(ctx, params)
		if err != nil {
			return err
		}
		if n != 1 {
			return conflictError{"version_conflict", "A vistoria foi alterada por outra pessoa. Recarregue e tente de novo."}
		}
		if out, err = oneSurvey(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// surveyChanges valida o novo estado: realizada exige data (até hoje no fuso da empresa), tipo de telhado e o que
// foi encontrado; cancelada exige motivo. Fotos não são exigidas nesta fase (a engenharia envia na fatia 4b).
func surveyChanges(ctx context.Context, q *dbgen.Queries, a projAccess, req apitypes.SiteSurveyUpdate) (dbgen.SurveyUpdateParams, error) {
	var v dbgen.SurveyUpdateParams
	status := string(req.Status)
	if !req.Status.Valid() {
		return v, invalidError{"status", "invalid"}
	}
	if req.ScheduledFor.IsZero() {
		return v, invalidError{"scheduled_for", "required"}
	}
	assignee, err := surveyAssignee(ctx, q, a, &req.AssigneeMembershipId)
	if err != nil {
		return v, err
	}
	v.Status, v.ScheduledFor, v.AssigneeMembershipID = status, pgtype.Date{Time: req.ScheduledFor.Time, Valid: true}, assignee
	if req.RoofType != nil {
		if !apitypes.RoofType(*req.RoofType).Valid() {
			return v, invalidError{"roof_type", "invalid"}
		}
		v.RoofType = ptr(string(*req.RoofType))
	}
	if req.UsableAreaM2 != nil {
		if *req.UsableAreaM2 <= 0 || *req.UsableAreaM2 > 9_999_999 {
			return v, invalidError{"usable_area_m2", "out_of_range"}
		}
		v.UsableAreaM2 = ptr(strconv.FormatFloat(*req.UsableAreaM2, 'f', 2, 64))
	}
	if v.ShadingNotes, err = optionalText("shading_notes", req.ShadingNotes, 1000); err != nil {
		return v, err
	}
	if v.Findings, err = optionalText("findings", req.Findings, 2000); err != nil {
		return v, err
	}
	if v.CancelReason, err = optionalText("cancel_reason", req.CancelReason, 300); err != nil {
		return v, err
	}
	v.PerformedOn = pgDate(req.PerformedOn)
	switch status {
	case "done":
		switch {
		case !v.PerformedOn.Valid:
			return v, invalidError{"performed_on", "required"}
		case v.RoofType == nil:
			return v, invalidError{"roof_type", "required"}
		case v.Findings == nil:
			return v, invalidError{"findings", "required"}
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return v, err
		}
		if v.PerformedOn.Time.After(today.Time) {
			return v, invalidError{"performed_on", "future"}
		}
	case "cancelled":
		if v.CancelReason == nil {
			return v, invalidError{"cancel_reason", "required"}
		}
	}
	return v, nil
}

// surveyAssignee: sem indicação, quem agenda; outra pessoa (membro ativo) só com escopo de empresa.
func surveyAssignee(ctx context.Context, q *dbgen.Queries, a projAccess, want *openapi_types.UUID) (uuid.UUID, error) {
	if want == nil || *want == a.membership {
		return a.membership, nil
	}
	if a.scope != authorization.ScopeTenant {
		return uuid.Nil, invalidError{"assignee_membership_id", "not_allowed"}
	}
	ok, err := q.CrmIsActiveMember(ctx, *want)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok {
		return uuid.Nil, invalidError{"assignee_membership_id", "not_active_member"}
	}
	return *want, nil
}

func loadSurveys(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.SiteSurvey, error) {
	rows, err := q.SurveyList(ctx, dbgen.SurveyListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.SiteSurvey, 0, len(rows))
	for _, v := range rows {
		item := apitypes.SiteSurvey{Id: v.ID, Status: apitypes.SurveyStatus(v.Status), ScheduledFor: *apiDate(v.ScheduledFor),
			AssigneeMembershipId: v.AssigneeMembershipID, AssigneeName: v.AssigneeName, PerformedOn: apiDate(v.PerformedOn),
			ShadingNotes: v.ShadingNotes, Findings: v.Findings, CancelReason: v.CancelReason, ClosedAt: v.ClosedAt,
			Version: int(v.Version), CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}
		if v.RoofType != nil {
			item.RoofType = ptr(apitypes.RoofType(*v.RoofType))
		}
		if v.UsableAreaM2.Valid {
			f, err := v.UsableAreaM2.Float64Value()
			if err != nil {
				return nil, fmt.Errorf("área da vistoria: %w", err)
			}
			item.UsableAreaM2 = ptr(f.Float64)
		}
		out = append(out, item)
	}
	return out, nil
}

func oneSurvey(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.SiteSurvey, error) {
	list, err := loadSurveys(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.SiteSurvey{}, err
	}
	if len(list) != 1 {
		return apitypes.SiteSurvey{}, errNotFound
	}
	return list[0], nil
}
