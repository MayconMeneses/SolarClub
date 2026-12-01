package commercial

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/httpserver"
)

// Checklist aplicado ao projeto (docs/adr/0022). Leitura no alcance do projeto (project.record.read); aplicar e
// responder com project.checklist.write. A versão fica fixada; respostas guardam autor e data e cada mudança é
// auditada. Concluído ou cancelado é definitivo (também no banco).

func (h *Handlers) listProjectChecklistOptions(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.checklist.options", ResourceType: "project", ResourceID: &id}
	out := apitypes.ProjectChecklistOptionList{Items: []apitypes.ProjectChecklistOption{}}
	err := h.inProject(r, p, "project.checklist.write", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		rows, err := q.PchkAvailable(ctx)
		for _, o := range rows {
			out.Items = append(out.Items, apitypes.ProjectChecklistOption{TemplateId: o.TemplateID, Name: o.Name,
				VersionNumber: int(o.Number), ItemCount: int(o.ItemCount)})
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listProjectChecklists(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.checklist.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.ProjectChecklistList
	err := h.inProject(r, p, "project.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out.Items, err = loadProjectChecklists(ctx, q, id, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) applyProjectChecklist(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.ProjectChecklistCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.checklist.apply", ResourceType: "project_checklist", ResourceID: &id}
	var out apitypes.ProjectChecklist
	err := h.inProject(r, p, "project.checklist.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		v, err := q.PchkLatestOfTemplate(ctx, req.TemplateId)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidError{"template_id", "not_published"}
		}
		if err != nil {
			return err
		}
		if v.ArchivedAt != nil {
			return conflictError{"template_archived", "Modelo arquivado. Escolha outro modelo."}
		}
		if req.SurveyId != nil {
			s, err := q.SurveyLock(ctx, dbgen.SurveyLockParams{ProjectID: projectID, ID: *req.SurveyId})
			if errors.Is(err, pgx.ErrNoRows) {
				return invalidError{"survey_id", "not_found"}
			}
			if err != nil {
				return err
			}
			if s.Status != "scheduled" {
				return conflictError{"survey_closed", "Vistoria realizada ou cancelada não recebe checklist."}
			}
		}
		if req.InstallationId != nil {
			if _, err := lockActiveInstallation(ctx, q, projectID, *req.InstallationId); errors.Is(err, errNotFound) {
				return invalidError{"installation_id", "not_found"}
			} else if err != nil {
				return err
			}
		}
		if err := q.PchkCreate(ctx, dbgen.PchkCreateParams{ID: id, ProjectID: projectID, VersionID: v.ID, SurveyID: req.SurveyId, InstallationID: req.InstallationId,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = oneProjectChecklist(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) answerChecklistItem(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "checklistId")
	if !ok {
		return
	}
	itemID, ok := pathUUID(w, r, "itemId")
	if !ok {
		return
	}
	var req apitypes.ChecklistAnswer
	if !decodeFull(w, r, &req, "version", "checked", "text_value", "document_id") {
		return
	}
	ev := audit.Event{Action: "project.checklist.answer", ResourceType: "project_checklist", ResourceID: &id}
	var out apitypes.ProjectChecklist
	err := h.inProject(r, p, "project.checklist.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		c, err := lockOpenChecklist(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		kind, err := q.PchkItemKind(ctx, dbgen.PchkItemKindParams{VersionID: c.VersionID, ID: itemID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		text, err := optionalText("text_value", req.TextValue, 2000)
		if err != nil {
			return err
		}
		if req.Checked == nil && text == nil && req.DocumentId == nil {
			if err := q.PchkDeleteResponse(ctx, dbgen.PchkDeleteResponseParams{ChecklistID: id, ItemID: itemID}); err != nil {
				return err
			}
		} else {
			if err := answerMatchesKind(kind, req.Checked, text, req.DocumentId); err != nil {
				return err
			}
			if req.DocumentId != nil {
				ok, err := q.PchkEvidenceOK(ctx, dbgen.PchkEvidenceOKParams{DocumentID: *req.DocumentId, ProjectID: projectID})
				if err != nil {
					return err
				}
				if !ok {
					return invalidError{"document_id", "evidence_invalid"}
				}
			}
			if err := q.PchkUpsertResponse(ctx, dbgen.PchkUpsertResponseParams{ID: mustV7(), ChecklistID: id, ItemID: itemID,
				Checked: req.Checked, TextValue: text, DocumentID: req.DocumentId, AnsweredByMembershipID: a.membership}); err != nil {
				return err
			}
		}
		if err := q.PchkBump(ctx, id); err != nil {
			return err
		}
		if out, err = oneProjectChecklist(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) completeProjectChecklist(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "checklistId")
	if !ok {
		return
	}
	var req apitypes.ChecklistComplete
	if !decodeFull(w, r, &req, "version") {
		return
	}
	ev := audit.Event{Action: "project.checklist.complete", ResourceType: "project_checklist", ResourceID: &id}
	var out apitypes.ProjectChecklist
	err := h.inProject(r, p, "project.checklist.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		c, err := lockOpenChecklist(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		missing, err := q.PchkMissing(ctx, dbgen.PchkMissingParams{VersionID: c.VersionID, ChecklistID: id})
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return invalidError{"required_items", "missing"}
		}
		// A evidência é conferida de novo na conclusão, não só quando foi informada.
		bad, err := q.PchkBadEvidence(ctx, id)
		if err != nil {
			return err
		}
		if len(bad) > 0 {
			return invalidError{"evidence", "evidence_invalid"}
		}
		m := a.membership
		if err := q.PchkClose(ctx, dbgen.PchkCloseParams{Status: "completed", ClosedByMembershipID: &m, ID: id}); err != nil {
			return err
		}
		if out, err = oneProjectChecklist(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// lockOpenChecklist trava o checklist do projeto, confere a versão e exige que esteja aberto.
func lockOpenChecklist(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID, version int) (dbgen.PchkLockRow, error) {
	c, err := q.PchkLock(ctx, dbgen.PchkLockParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errNotFound
	}
	if err != nil {
		return c, err
	}
	if c.Status != "open" {
		return c, conflictError{"checklist_closed", "Este checklist já foi concluído ou cancelado e não muda mais."}
	}
	if int(c.Version) != version {
		return c, conflictError{"version_conflict", "O checklist foi alterado por outra pessoa. Recarregue e tente de novo."}
	}
	return c, nil
}

// answerMatchesKind: exatamente um valor, do tipo do item.
func answerMatchesKind(kind string, checked *bool, text *string, doc *uuid.UUID) error {
	ok := false
	switch kind {
	case "check":
		ok = checked != nil && text == nil && doc == nil
	case "text":
		ok = text != nil && checked == nil && doc == nil
	case "photo":
		ok = doc != nil && checked == nil && text == nil
	}
	if !ok {
		return invalidError{"value", "kind_mismatch"}
	}
	return nil
}

func oneProjectChecklist(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.ProjectChecklist, error) {
	list, err := loadProjectChecklists(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.ProjectChecklist{}, err
	}
	if len(list) != 1 {
		return apitypes.ProjectChecklist{}, errNotFound
	}
	return list[0], nil
}

func loadProjectChecklists(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.ProjectChecklist, error) {
	rows, err := q.PchkList(ctx, dbgen.PchkListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.ProjectChecklist, 0, len(rows))
	for _, c := range rows {
		items, err := q.PchkItems(ctx, dbgen.PchkItemsParams{ChecklistID: c.ID, VersionID: c.VersionID})
		if err != nil {
			return nil, err
		}
		dto := apitypes.ProjectChecklist{Id: c.ID, Status: apitypes.ProjectChecklistStatus(c.Status), SurveyId: c.SurveyID, InstallationId: c.InstallationID,
			TemplateId: c.TemplateID, TemplateName: c.TemplateName, VersionNumber: int(c.VersionNumber),
			RequirementsSource: c.RequirementsSource, ClosedAt: c.ClosedAt, ClosedByName: c.ClosedByName,
			Version: int(c.Version), CreatedAt: c.CreatedAt, Items: make([]apitypes.ProjectChecklistItem, 0, len(items))}
		for _, it := range items {
			dto.Items = append(dto.Items, apitypes.ProjectChecklistItem{ItemId: it.ID, Position: int(it.Position), Label: it.Label,
				Kind: apitypes.ChecklistItemKind(it.Kind), Required: it.Required, HelpText: it.HelpText, Checked: it.Checked,
				TextValue: it.TextValue, DocumentId: it.DocumentID, DocumentName: it.DocumentName,
				AnsweredByName: it.AnsweredByName, AnsweredAt: it.AnsweredAt})
		}
		out = append(out, dto)
	}
	return out, nil
}
