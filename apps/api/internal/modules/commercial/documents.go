package commercial

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/storage"
)

// Documentos da oportunidade (docs/adr/0013, Especificação Técnica §9.3). Posse herdada da oportunidade (H6).

const (
	uploadTTL   = 10 * time.Minute
	downloadTTL = time.Minute
)

func (h *Handlers) documentsOff(w http.ResponseWriter, r *http.Request) bool {
	if h.Storage.Enabled {
		return false
	}
	httpserver.WriteProblem(w, r, http.StatusServiceUnavailable, "documents_unavailable", "Documentos indisponíveis neste ambiente")
	return true
}

func (h *Handlers) listOpportunityDocuments(w http.ResponseWriter, r *http.Request) {
	oppID, ok := pathUUID(w, r, "opportunityId")
	if ok {
		h.listDocuments(w, r, func(ctx context.Context, q *dbgen.Queries, a access) (uuid.UUID, error) {
			_, err := reachOpportunity(ctx, q, a, oppID)
			return oppID, err
		})
	}
}

// listProjectDocuments: H20, o projeto mostra os documentos da oportunidade de origem (referência, não cópia).
// Alcance de projeto (ADR 0019 H33): a engenharia vinculada vê só os tipos técnicos; o filtro fica na consulta.
func (h *Handlers) listProjectDocuments(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "document.file.list", ResourceType: "document"}
	out := apitypes.DocumentList{Items: []apitypes.Document{}}
	err := h.inProject(r, p, "document.file.read", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		oppID, err := q.DocProjectOpportunity(ctx, dbgen.DocProjectOpportunityParams{ProjectID: projectID})
		if err != nil {
			return err
		}
		rows, err := q.DocList(ctx, dbgen.DocListParams{OpportunityID: oppID, Kinds: docReachFor(a).kinds})
		for _, d := range rows {
			out.Items = append(out.Items, documentDTO(dbgen.DocGetRow(d)))
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listDocuments(w http.ResponseWriter, r *http.Request, target func(context.Context, *dbgen.Queries, access) (uuid.UUID, error)) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	ev := audit.Event{Action: "document.file.list", ResourceType: "document"}
	out := apitypes.DocumentList{Items: []apitypes.Document{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "document.file.read")
		if err != nil {
			return err
		}
		oppID, err := target(ctx, q, a)
		if err != nil {
			return err
		}
		rows, err := q.DocList(ctx, dbgen.DocListParams{OpportunityID: oppID})
		for _, d := range rows {
			out.Items = append(out.Items, documentDTO(dbgen.DocGetRow(d)))
		}
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createUploadIntent(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	oppID, ok := pathUUID(w, r, "opportunityId")
	if !ok {
		return
	}
	var req apitypes.UploadIntentCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "document.file.upload_intent", ResourceType: "document", ResourceID: &id}
	var out apitypes.UploadIntent
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorize(ctx, q, "document.file.upload")
		if err != nil {
			return err
		}
		if _, err := reachOpportunity(ctx, q, a, oppID); err != nil {
			return err
		}
		if out, err = h.newUploadIntent(ctx, q, p, a.membership, oppID, id, req); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// createProjectUploadIntent envia documento pelo projeto, para a oportunidade de origem (ADR 0020). Empresa e
// vendedor (pela venda) enviam como na oportunidade; o escopo de projeto (engenharia vinculada) só foto do local,
// em imagem.
func (h *Handlers) createProjectUploadIntent(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.UploadIntentCreate
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "document.file.upload_intent", ResourceType: "document", ResourceID: &id}
	var out apitypes.UploadIntent
	err := h.inProject(r, p, "document.file.upload", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if a.technical() {
			if string(req.Kind) != "site_photo" {
				return invalidError{"kind", "not_allowed"}
			}
			if string(req.ContentType) != "image/jpeg" && string(req.ContentType) != "image/png" {
				return invalidError{"content_type", "not_allowed"}
			}
		}
		oppID, err := q.DocProjectOpportunity(ctx, dbgen.DocProjectOpportunityParams{ProjectID: projectID})
		if err != nil {
			return err
		}
		if out, err = h.newUploadIntent(ctx, q, p, a.membership, oppID, id, req); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// newUploadIntent valida o pedido, cria o documento pendente e devolve o link de envio de uso único.
func (h *Handlers) newUploadIntent(ctx context.Context, q *dbgen.Queries, p *authn.Principal, member, oppID, id uuid.UUID,
	req apitypes.UploadIntentCreate) (apitypes.UploadIntent, error) {
	var out apitypes.UploadIntent
	if !req.Kind.Valid() {
		return out, invalidError{"kind", "invalid"}
	}
	if !storage.AllowedTypes[string(req.ContentType)] {
		return out, invalidError{"content_type", "not_allowed"}
	}
	if req.Size < 1 || req.Size > h.Storage.MaxSize {
		return out, invalidError{"size", "too_large"}
	}
	name, err := safeFileName(req.OriginalName)
	if err != nil {
		return out, err
	}
	expires := time.Now().Add(uploadTTL)
	if err := q.DocCreate(ctx, dbgen.DocCreateParams{ID: id, OpportunityID: oppID, Kind: string(req.Kind), OriginalName: name,
		ContentType: string(req.ContentType), DeclaredSize: req.Size, StorageKey: storage.Key(*p.TenantID, id),
		UploadedByMembershipID: member, UploadExpiresAt: expires}); err != nil {
		return out, err
	}
	d, err := q.DocGet(ctx, dbgen.DocGetParams{ID: id})
	if err != nil {
		return out, err
	}
	token := h.Storage.Signer.Sign(storage.Claims{Purpose: storage.PurposeUpload, TenantID: *p.TenantID, UserID: p.UserID,
		DocumentID: id, Expires: expires})
	return apitypes.UploadIntent{Document: documentDTO(d), UploadUrl: "/api/v1/storage/uploads/" + token, ExpiresAt: expires.UTC()}, nil
}

// completeDocumentUpload confere o checksum do cliente com o calculado no recebimento. Igual: quarentena e job de
// verificação na mesma transação. Diferente: o documento é recusado (fica registrado) e a resposta é 422.
func (h *Handlers) completeDocumentUpload(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "documentId")
	if !ok {
		return
	}
	var req apitypes.DocumentComplete
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	want, err := hex.DecodeString(req.Sha256)
	if err != nil || len(want) != 32 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido", httpserver.FieldError{Field: "sha256", Code: "invalid"})
		return
	}
	ev := audit.Event{Action: "document.file.complete", ResourceType: "document", ResourceID: &id}
	var out apitypes.Document
	mismatch := false
	err = database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "document.file.upload")
		if err != nil {
			return err
		}
		doc, err := reachDocumentIn(ctx, q, uploadReachFor(a), id)
		if err != nil {
			return err
		}
		d, err := q.DocLock(ctx, id)
		if err != nil {
			return err
		}
		switch d.Status {
		case "pending", "expired":
			return conflictError{"upload_missing", "O arquivo ainda não foi enviado"}
		case "uploaded":
			if !bytes.Equal(d.Sha256, want) {
				mismatch = true
				if err := q.DocReject(ctx, dbgen.DocRejectParams{Reason: ptr("checksum_mismatch"), ID: id}); err != nil {
					return err
				}
			} else {
				if err := q.DocMarkQuarantined(ctx, id); err != nil {
					return err
				}
				if _, err := h.Jobs.InsertTx(ctx, tx, VerifyDocumentArgs{TenantID: *p.TenantID, DocumentID: id, ActorUserID: p.UserID}, nil); err != nil {
					return err
				}
				if err := logEvent(ctx, q, doc.OpportunityID, &a.membership, timelineEvent{kind: "document_added", refID: &id, label: &doc.OriginalName}); err != nil {
					return err
				}
			}
			if err := success(ctx, q, p, ev); err != nil {
				return err
			}
		}
		g, err := q.DocGet(ctx, dbgen.DocGetParams{ID: id})
		out = documentDTO(g)
		return err
	})
	h.respond(w, r, p, ev, err, func() {
		if mismatch {
			httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "checksum_mismatch", "O arquivo recebido não confere. Envie de novo.",
				httpserver.FieldError{Field: "sha256", Code: "mismatch"})
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, out)
	})
}

func (h *Handlers) createDownloadURL(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "documentId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "document.file.download_url", ResourceType: "document", ResourceID: &id}
	var out apitypes.DownloadUrl
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "document.file.download")
		if err != nil {
			return err
		}
		d, err := reachDocumentIn(ctx, q, docReachFor(a), id)
		if err != nil {
			return err
		}
		if d.Status != "verified" {
			return conflictError{"document_not_ready", "O documento ainda não foi verificado"}
		}
		expires := time.Now().Add(downloadTTL)
		token := h.Storage.Signer.Sign(storage.Claims{Purpose: storage.PurposeDownload, TenantID: *p.TenantID, UserID: p.UserID,
			DocumentID: id, Expires: expires})
		out = apitypes.DownloadUrl{Url: "/api/v1/storage/downloads/" + token, ExpiresAt: expires.UTC()}
		return success(ctx, q, p, ev) // emissão do link de download é auditada
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// docReach é o alcance de leitura e download de documento: empresa, vendedor (pela oportunidade) ou vínculo ao
// projeto, este só com os tipos técnicos (ADR 0019 H33: contrato traz valores e fica fora do acesso técnico) ou, para
// a equipe de campo, só com foto do local (ADR 0046).
type docReach struct {
	owner, member *uuid.UUID
	kinds         []string
	field         *docReach // segunda chance de quem também é da equipe de campo (ADR 0046)
}

var technicalDocKinds = []string{"site_photo", "energy_bill"}

func docReachFor(a projAccess) docReach {
	owner, member := a.filters()
	r := docReach{owner: owner, member: member}
	if a.technical() {
		r.kinds = technicalDocKinds
	}
	if a.photoOnly {
		r.kinds = sitePhotoKinds
	}
	if a.alsoField {
		f := docReachFor(a.asField())
		r.field = &f
	}
	return r
}

// uploadReachFor: enviar e concluir; o escopo de projeto só alcança foto do local (ADR 0020).
func uploadReachFor(a projAccess) docReach {
	r := docReachFor(a)
	if a.technical() {
		r.kinds = sitePhotoKinds
	}
	return r
}

var sitePhotoKinds = []string{"site_photo"}

func reachDocumentIn(ctx context.Context, q *dbgen.Queries, r docReach, id uuid.UUID) (dbgen.DocGetRow, error) {
	d, err := q.DocGet(ctx, dbgen.DocGetParams{ID: id, Owner: r.owner, Member: r.member, Kinds: r.kinds})
	if errors.Is(err, pgx.ErrNoRows) {
		if r.field != nil {
			return reachDocumentIn(ctx, q, *r.field, id)
		}
		return d, errNotFound
	}
	return d, err
}

// reachDocument: alcance pela oportunidade dona do documento; fora dele → errNotFound.
func reachDocument(ctx context.Context, q *dbgen.Queries, a access, id uuid.UUID) (dbgen.DocGetRow, error) {
	d, err := q.DocGet(ctx, dbgen.DocGetParams{ID: id, Owner: a.owner()})
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errNotFound
	}
	return d, err
}

// safeFileName guarda só um nome de exibição: sem pastas, sem caracteres de controle. Nunca vira caminho.
func safeFileName(name string) (string, error) {
	// path.Base (só "/"), não filepath.Base: no Windows filepath.Base("/") devolve uma barra invertida (achado no teste).
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if strings.Trim(name, "./ ") == "" || len([]rune(name)) > 200 {
		return "", invalidError{"original_name", "invalid"}
	}
	return name, nil
}

func ptr[T any](v T) *T { return &v }

func documentDTO(d dbgen.DocGetRow) apitypes.Document {
	size := d.DeclaredSize
	if d.Size != nil {
		size = *d.Size
	}
	return apitypes.Document{Id: d.ID, OpportunityId: d.OpportunityID, Kind: apitypes.DocumentKind(d.Kind), OriginalName: d.OriginalName,
		ContentType: apitypes.DocumentContentType(d.ContentType), Size: size, Status: apitypes.DocumentStatus(d.Status),
		RejectReason: d.RejectReason, UploadedByName: d.UploadedByName, CreatedAt: d.CreatedAt, VerifiedAt: d.VerifiedAt,
		CustomerPublishedAt: d.CustomerPublishedAt}
}

var _ river.JobArgs = VerifyDocumentArgs{}
