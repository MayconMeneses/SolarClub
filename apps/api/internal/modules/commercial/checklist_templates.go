package commercial

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

// Modelos de checklist versionados (docs/adr/0021). Só a administração da empresa escreve modelos
// (checklist.template.manage, escopo de empresa). A versão publicada é imutável no banco; mudar o conteúdo exige
// nova versão. O sistema não traz conteúdo de segurança: o texto é da empresa, que declara a origem dos requisitos.

const maxChecklistItems = 100

// inTemplates abre a transação do tenant e exige checklist.template.manage com escopo de empresa.
func (h *Handlers) inTemplates(r *http.Request, p *authn.Principal, fn func(ctx context.Context, q *dbgen.Queries, a access) error) error {
	return database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "checklist.template.manage")
		if err != nil {
			return err
		}
		if !a.tenantWide() {
			return errDenied
		}
		return fn(ctx, q, a)
	})
}

func (h *Handlers) listChecklistTemplates(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "checklist.template.list", ResourceType: "checklist_template"}
	out := apitypes.ChecklistTemplateList{Items: []apitypes.ChecklistTemplateSummary{}}
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, _ access) error {
		rows, err := q.ChkListTemplates(ctx)
		for _, t := range rows {
			s := apitypes.ChecklistTemplateSummary{Id: t.ID, Name: t.Name, Archived: t.ArchivedAt != nil,
				HasDraft: t.HasDraft, Version: int(t.Version), UpdatedAt: t.UpdatedAt}
			if t.PublishedNumber > 0 {
				n := int(t.PublishedNumber)
				s.PublishedNumber = &n
			}
			out.Items = append(out.Items, s)
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	var req apitypes.ChecklistTemplateCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "checklist.template.create", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistTemplate
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, a access) error {
		name, err := requiredText("name", req.Name, 120)
		if err != nil {
			return err
		}
		if err := q.ChkCreateTemplate(ctx, dbgen.ChkCreateTemplateParams{ID: id, Name: name, CreatedByMembershipID: a.membership}); err != nil {
			return nameTaken(err)
		}
		if err := q.ChkCreateVersion(ctx, dbgen.ChkCreateVersionParams{ID: mustV7(), TemplateID: id, Number: 1,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if out, err = loadTemplate(ctx, q, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "templateId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "checklist.template.read", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistTemplate
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, _ access) error {
		var err error
		out, err = loadTemplate(ctx, q, id)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) updateChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "templateId")
	if !ok {
		return
	}
	var req apitypes.ChecklistTemplateUpdate
	if !decodeFull(w, r, &req, "version", "name", "archived") {
		return
	}
	ev := audit.Event{Action: "checklist.template.update", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistTemplate
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, _ access) error {
		name, err := requiredText("name", req.Name, 120)
		if err != nil {
			return err
		}
		cur, err := q.ChkLockTemplate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if int(cur.Version) != req.Version {
			return conflictError{"version_conflict", "O modelo foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		if _, err := q.ChkUpdateTemplate(ctx, dbgen.ChkUpdateTemplateParams{Name: name, Archived: req.Archived, ID: id,
			ExpectedVersion: cur.Version}); err != nil {
			return nameTaken(err)
		}
		if out, err = loadTemplate(ctx, q, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// createChecklistVersion abre um rascunho novo copiando os itens e a origem da última versão publicada.
func (h *Handlers) createChecklistVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "templateId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "checklist.version.create", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistVersion
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, a access) error {
		t, err := lockTemplate(ctx, q, id)
		if err != nil {
			return err
		}
		if t.ArchivedAt != nil {
			return conflictError{"template_archived", "Modelo arquivado. Reative o modelo para criar versão."}
		}
		versions, err := q.ChkListVersions(ctx, id)
		if err != nil {
			return err
		}
		for _, v := range versions {
			if v.Status == "draft" {
				return conflictError{"draft_exists", "Já existe uma versão em rascunho deste modelo."}
			}
		}
		last, err := q.ChkLatestPublished(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return conflictError{"draft_exists", "Já existe uma versão em rascunho deste modelo."}
		}
		if err != nil {
			return err
		}
		items, err := q.ChkListItems(ctx, last.ID)
		if err != nil {
			return err
		}
		next, err := q.ChkNextNumber(ctx, id)
		if err != nil {
			return err
		}
		vid := mustV7()
		if err := q.ChkCreateVersion(ctx, dbgen.ChkCreateVersionParams{ID: vid, TemplateID: id, Number: next,
			RequirementsSource: last.RequirementsSource, CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		for _, it := range items {
			if err := q.ChkInsertItem(ctx, dbgen.ChkInsertItemParams{ID: mustV7(), VersionID: vid, Position: it.Position,
				Label: it.Label, Kind: it.Kind, Required: it.Required, HelpText: it.HelpText}); err != nil {
				return err
			}
		}
		if out, err = loadChecklistVersion(ctx, q, id, next); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getChecklistVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := checklistVersionPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "checklist.version.read", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistVersion
	err := h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, _ access) error {
		var err error
		out, err = loadChecklistVersion(ctx, q, id, number)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) saveChecklistDraft(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := checklistVersionPath(w, r)
	if !ok {
		return
	}
	var req apitypes.ChecklistDraftUpdate
	if !decodeFull(w, r, &req, "revision", "requirements_source", "items") {
		return
	}
	ev := audit.Event{Action: "checklist.version.save", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistVersion
	err := h.withChecklistDraft(r, p, id, number, req.Revision, func(ctx context.Context, q *dbgen.Queries, vid uuid.UUID, _ access) error {
		source, err := optionalText("requirements_source", req.RequirementsSource, 1000)
		if err != nil {
			return err
		}
		items, err := validChecklistItems(req.Items)
		if err != nil {
			return err
		}
		if err := q.ChkDeleteItems(ctx, vid); err != nil {
			return err
		}
		for i, it := range items {
			it.ID, it.VersionID, it.Position = mustV7(), vid, int32(i+1)
			if err := q.ChkInsertItem(ctx, it); err != nil {
				return err
			}
		}
		if err := q.ChkSaveDraft(ctx, dbgen.ChkSaveDraftParams{RequirementsSource: source, ID: vid}); err != nil {
			return err
		}
		if out, err = loadChecklistVersion(ctx, q, id, number); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) publishChecklistVersion(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, number, ok := checklistVersionPath(w, r)
	if !ok {
		return
	}
	var req apitypes.ChecklistPublish
	if !decodeFull(w, r, &req, "revision") {
		return
	}
	ev := audit.Event{Action: "checklist.version.publish", ResourceType: "checklist_template", ResourceID: &id}
	var out apitypes.ChecklistVersion
	err := h.withChecklistDraft(r, p, id, number, req.Revision, func(ctx context.Context, q *dbgen.Queries, vid uuid.UUID, a access) error {
		cur, err := q.ChkGetVersion(ctx, dbgen.ChkGetVersionParams{TemplateID: id, Number: number})
		if err != nil {
			return err
		}
		if cur.RequirementsSource == nil {
			return invalidError{"requirements_source", "required"}
		}
		items, err := q.ChkListItems(ctx, vid)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return invalidError{"items", "empty"}
		}
		m := a.membership
		if err := q.ChkPublish(ctx, dbgen.ChkPublishParams{PublishedByMembershipID: &m, ID: vid}); err != nil {
			return err
		}
		if out, err = loadChecklistVersion(ctx, q, id, number); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// withChecklistDraft trava a versão, confere que é rascunho e que a revisão bate.
func (h *Handlers) withChecklistDraft(r *http.Request, p *authn.Principal, id uuid.UUID, number int32, revision int,
	fn func(ctx context.Context, q *dbgen.Queries, vid uuid.UUID, a access) error) error {
	return h.inTemplates(r, p, func(ctx context.Context, q *dbgen.Queries, a access) error {
		t, err := lockTemplate(ctx, q, id)
		if err != nil {
			return err
		}
		if t.ArchivedAt != nil {
			return conflictError{"template_archived", "Modelo arquivado. Reative o modelo para editar ou publicar."}
		}
		v, err := q.ChkLockVersion(ctx, dbgen.ChkLockVersionParams{TemplateID: id, Number: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if v.Status != "draft" {
			return conflictError{"version_published", "Esta versão já foi publicada e não muda mais. Crie uma nova versão."}
		}
		if int(v.Revision) != revision {
			return conflictError{"version_conflict", "O rascunho foi alterado por outra pessoa. Recarregue e tente de novo."}
		}
		return fn(ctx, q, v.ID, a)
	})
}

func lockTemplate(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (dbgen.ChkGetTemplateRow, error) {
	if _, err := q.ChkLockTemplate(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ChkGetTemplateRow{}, errNotFound
	} else if err != nil {
		return dbgen.ChkGetTemplateRow{}, err
	}
	return q.ChkGetTemplate(ctx, id)
}

func validChecklistItems(in []apitypes.ChecklistItemInput) ([]dbgen.ChkInsertItemParams, error) {
	if len(in) > maxChecklistItems {
		return nil, invalidError{"items", "too_many"}
	}
	out := make([]dbgen.ChkInsertItemParams, 0, len(in))
	for i, it := range in {
		field := "items[" + strconv.Itoa(i) + "]"
		label, err := requiredText(field+".label", it.Label, 200)
		if err != nil {
			return nil, err
		}
		if !it.Kind.Valid() {
			return nil, invalidError{field + ".kind", "invalid"}
		}
		help, err := optionalText(field+".help_text", it.HelpText, 500)
		if err != nil {
			return nil, err
		}
		out = append(out, dbgen.ChkInsertItemParams{Label: label, Kind: string(it.Kind), Required: it.Required, HelpText: help})
	}
	return out, nil
}

func loadTemplate(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (apitypes.ChecklistTemplate, error) {
	t, err := q.ChkGetTemplate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apitypes.ChecklistTemplate{}, errNotFound
	}
	if err != nil {
		return apitypes.ChecklistTemplate{}, err
	}
	rows, err := q.ChkListVersions(ctx, id)
	if err != nil {
		return apitypes.ChecklistTemplate{}, err
	}
	out := apitypes.ChecklistTemplate{Id: t.ID, Name: t.Name, Archived: t.ArchivedAt != nil, Version: int(t.Version),
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Versions: make([]apitypes.ChecklistVersionSummary, 0, len(rows))}
	for _, v := range rows {
		out.Versions = append(out.Versions, apitypes.ChecklistVersionSummary{Number: int(v.Number),
			Status: apitypes.ChecklistVersionStatus(v.Status), ItemCount: int(v.ItemCount), PublishedAt: v.PublishedAt,
			UpdatedAt: v.UpdatedAt})
	}
	return out, nil
}

func loadChecklistVersion(ctx context.Context, q *dbgen.Queries, id uuid.UUID, number int32) (apitypes.ChecklistVersion, error) {
	v, err := q.ChkGetVersion(ctx, dbgen.ChkGetVersionParams{TemplateID: id, Number: number})
	if errors.Is(err, pgx.ErrNoRows) {
		return apitypes.ChecklistVersion{}, errNotFound
	}
	if err != nil {
		return apitypes.ChecklistVersion{}, err
	}
	rows, err := q.ChkListItems(ctx, v.ID)
	if err != nil {
		return apitypes.ChecklistVersion{}, err
	}
	out := apitypes.ChecklistVersion{TemplateId: id, Number: int(v.Number), Status: apitypes.ChecklistVersionStatus(v.Status),
		RequirementsSource: v.RequirementsSource, Revision: int(v.Revision), PublishedAt: v.PublishedAt,
		PublishedByName: v.PublishedByName, UpdatedAt: v.UpdatedAt, Items: make([]apitypes.ChecklistItem, 0, len(rows))}
	for _, it := range rows {
		out.Items = append(out.Items, apitypes.ChecklistItem{Id: it.ID, Position: int(it.Position), Label: it.Label,
			Kind: apitypes.ChecklistItemKind(it.Kind), Required: it.Required, HelpText: it.HelpText})
	}
	return out, nil
}

// checklistVersionPath lê templateId e number da rota.
func checklistVersionPath(w http.ResponseWriter, r *http.Request) (uuid.UUID, int32, bool) {
	id, ok := pathUUID(w, r, "templateId")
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

// nameTaken traduz a violação do nome único por empresa em 409.
func nameTaken(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "checklist_templates_name_uq" {
		return conflictError{"template_name_taken", "Já existe um modelo com este nome."}
	}
	return err
}
