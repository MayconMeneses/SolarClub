package commercial

// Fotos do chamado do portal (docs/adr/0033). O cliente envia pelo mesmo caminho dos documentos (link de uso único,
// checksum, quarentena e verificação no worker); a equipe baixa pelo chamado, com ticket.record.read no projeto.

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/storage"
)

const (
	ticketPhotosMax    = 5
	ticketPhotoMaxSize = 10 << 20
)

func photoPath(w http.ResponseWriter, r *http.Request) (ticket, photo uuid.UUID, ok bool) {
	if ticket, ok = pathUUID(w, r, "ticketId"); !ok {
		return
	}
	photo, ok = pathUUID(w, r, "photoId")
	return
}

// createPortalPhotoIntent: o chamado fica travado, então dois pedidos ao mesmo tempo não passam do limite.
func (h *Handlers) createPortalPhotoIntent(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) || !h.portalWriteAllowed(w, r, p) {
		return
	}
	ticket, ok := pathUUID(w, r, "ticketId")
	if !ok {
		return
	}
	var req apitypes.TicketPhotoCreate
	if !decodeFull(w, r, &req, "original_name", "content_type", "size") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "customer.portal.ticket.photo_intent", ResourceType: "document", ResourceID: &id}
	var out apitypes.TicketPhotoIntent
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, member, err := portalWriter(ctx, q, p)
		if err != nil {
			return err
		}
		cur, err := q.PortalTicketLock(ctx, dbgen.PortalTicketLockParams{ID: ticket, CustomerID: acct.CustomerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		name, err := h.photoIntentChecks(ctx, q, req, ticket, cur.Status, true)
		if err != nil {
			return err
		}
		oppID, err := q.DocProjectOpportunity(ctx, dbgen.DocProjectOpportunityParams{ProjectID: cur.ProjectID})
		if err != nil {
			return err
		}
		expires := time.Now().Add(uploadTTL)
		if err := q.DocCreate(ctx, dbgen.DocCreateParams{ID: id, OpportunityID: oppID, Kind: "ticket_photo", OriginalName: name,
			ContentType: string(req.ContentType), DeclaredSize: req.Size, StorageKey: storage.Key(*p.TenantID, id),
			UploadedByMembershipID: member, UploadExpiresAt: expires, TicketID: &ticket}); err != nil {
			return err
		}
		token := h.Storage.Signer.Sign(storage.Claims{Purpose: storage.PurposeCustomerUpload, TenantID: *p.TenantID,
			UserID: p.UserID, DocumentID: id, Expires: expires})
		out = apitypes.TicketPhotoIntent{Id: id, ExpiresAt: expires.UTC(), UploadUrl: "/api/v1/storage/uploads/" + token}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// completePortalPhoto confere o checksum e põe a foto em quarentena, com o job de verificação na mesma transação.
func (h *Handlers) completePortalPhoto(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	ticket, id, ok := photoPath(w, r)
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
	ev := audit.Event{Action: "customer.portal.ticket.photo", ResourceType: "document", ResourceID: &id}
	var out apitypes.PortalTicket
	mismatch := false
	err = database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		acct, _, err := portalWriter(ctx, q, p)
		if err != nil {
			return err
		}
		// Só foto do próprio lado: o cliente não conclui (nem recusa) foto da equipe (ADR 0043).
		if d, err := ticketPhoto(ctx, q, ticket, dbgen.TicketPhotoGetParams{ID: id, Customer: &acct.CustomerID}); err != nil {
			return err
		} else if !d.FromCustomer {
			return errNotFound
		}
		if mismatch, err = h.quarantinePhoto(ctx, q, tx, p, id, want, ev); err != nil {
			return err
		}
		if err := notifyTicket(ctx, q, ticket); err != nil {
			return err
		}
		out, err = onePortalTicket(ctx, q, acct, ticket)
		return err
	})
	h.respondPhoto(w, r, p, ev, err, mismatch, out)
}

// photoIntentChecks: chamado ativo, tipo, tamanho, nome e vaga do lado de quem envia. O chamado já está travado.
func (h *Handlers) photoIntentChecks(ctx context.Context, q *dbgen.Queries, req apitypes.TicketPhotoCreate, ticket uuid.UUID,
	status string, fromCustomer bool) (string, error) {
	if closedTicket(status) {
		return "", conflictError{"ticket_not_active", "Chamado resolvido não recebe foto"}
	}
	if !req.ContentType.Valid() {
		return "", invalidError{"content_type", "not_allowed"}
	}
	if req.Size < 1 || req.Size > min(h.Storage.MaxSize, ticketPhotoMaxSize) {
		return "", invalidError{"size", "too_large"}
	}
	name, err := safeFileName(req.OriginalName)
	if err != nil {
		return "", err
	}
	n, err := q.TicketPhotosCount(ctx, dbgen.TicketPhotosCountParams{TicketID: ticket, FromCustomer: fromCustomer})
	if err != nil {
		return "", err
	}
	if n >= ticketPhotosMax {
		return "", conflictError{"photo_limit", "Este chamado já tem o máximo de fotos"}
	}
	return name, nil
}

// quarantinePhoto confere o checksum e põe a foto em quarentena, com o job de verificação na mesma transação.
func (h *Handlers) quarantinePhoto(ctx context.Context, q *dbgen.Queries, tx pgx.Tx, p *authn.Principal, id uuid.UUID,
	want []byte, ev audit.Event) (mismatch bool, err error) {
	d, err := q.DocLock(ctx, id)
	if err != nil {
		return false, err
	}
	switch d.Status {
	case "pending", "expired":
		return false, conflictError{"upload_missing", "A foto ainda não foi enviada"}
	case "uploaded":
		if mismatch = !bytes.Equal(d.Sha256, want); mismatch {
			err = q.DocReject(ctx, dbgen.DocRejectParams{Reason: ptr("checksum_mismatch"), ID: id})
		} else if err = q.DocMarkQuarantined(ctx, id); err == nil {
			_, err = h.Jobs.InsertTx(ctx, tx, VerifyDocumentArgs{TenantID: *p.TenantID, DocumentID: id, ActorUserID: p.UserID}, nil)
		}
		if err != nil {
			return false, err
		}
		return mismatch, success(ctx, q, p, ev)
	}
	return false, nil
}

func (h *Handlers) respondPhoto(w http.ResponseWriter, r *http.Request, p *authn.Principal, ev audit.Event, err error, mismatch bool, out any) {
	h.respond(w, r, p, ev, err, func() {
		if mismatch {
			httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "checksum_mismatch", "O arquivo recebido não confere. Envie de novo.",
				httpserver.FieldError{Field: "sha256", Code: "mismatch"})
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, out)
	})
}

func (h *Handlers) createPortalPhotoDownloadURL(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	ticket, id, ok := photoPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.ticket.photo_url", ResourceType: "document", ResourceID: &id}
	var out apitypes.DownloadUrl
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		get := dbgen.TicketPhotoGetParams{ID: id, Customer: &acct.CustomerID}
		if out, err = h.photoDownloadURL(ctx, q, p, ticket, get, storage.PurposeCustomerDownload); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createTicketPhotoDownloadURL(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ticket, id, ok := photoPath(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.ticket.photo_url", ResourceType: "document", ResourceID: &id}
	var out apitypes.DownloadUrl
	err := h.inProject(r, p, "ticket.record.read", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		owner, member := a.filters()
		get := dbgen.TicketPhotoGetParams{ID: id, Project: &projectID, Owner: owner, Member: member}
		var err error
		if out, err = h.photoDownloadURL(ctx, q, p, ticket, get, storage.PurposeTicketPhotoDownload); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) photoDownloadURL(ctx context.Context, q *dbgen.Queries, p *authn.Principal, ticket uuid.UUID,
	get dbgen.TicketPhotoGetParams, purpose storage.Purpose) (apitypes.DownloadUrl, error) {
	d, err := ticketPhoto(ctx, q, ticket, get)
	if err != nil {
		return apitypes.DownloadUrl{}, err
	}
	if d.Status != "verified" {
		return apitypes.DownloadUrl{}, conflictError{"document_not_ready", "A foto ainda não foi verificada"}
	}
	expires := time.Now().Add(downloadTTL)
	token := h.Storage.Signer.Sign(storage.Claims{Purpose: purpose, TenantID: *p.TenantID, UserID: p.UserID, DocumentID: d.ID, Expires: expires})
	return apitypes.DownloadUrl{Url: "/api/v1/storage/downloads/" + token, ExpiresAt: expires.UTC()}, nil
}

// ticketPhoto: fora do alcance ou de outro chamado → errNotFound.
func ticketPhoto(ctx context.Context, q *dbgen.Queries, ticket uuid.UUID, get dbgen.TicketPhotoGetParams) (dbgen.TicketPhotoGetRow, error) {
	d, err := q.TicketPhotoGet(ctx, get)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && d.TicketID != ticket) {
		return d, errNotFound
	}
	return d, err
}

func ticketPhotos(ctx context.Context, q *dbgen.Queries, ticket uuid.UUID) ([]apitypes.TicketPhoto, error) {
	rows, err := q.TicketPhotos(ctx, ticket)
	out := make([]apitypes.TicketPhoto, 0, len(rows))
	for _, d := range rows {
		st := apitypes.TicketPhotoStatusProcessing
		switch d.Status {
		case "verified":
			st = apitypes.TicketPhotoStatusAvailable
		case "rejected":
			st = apitypes.TicketPhotoStatusRejected
		}
		out = append(out, apitypes.TicketPhoto{Id: d.ID, OriginalName: d.OriginalName, Status: st, CreatedAt: d.CreatedAt,
			FromCustomer: d.FromCustomer})
	}
	return out, err
}

// customerLinkUpload revalida, ao receber o arquivo, a conta de portal e o dono da foto.
func customerLinkUpload(ctx context.Context, q *dbgen.Queries, c storage.Claims) error {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return errBadLink
	}
	if err != nil {
		return err
	}
	if !g.Allows("customer.portal.ticket", authorization.ScopeSelf) {
		return errBadLink
	}
	acct, err := q.PortalAccountCustomer(ctx, g.MembershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errBadLink
	}
	if err != nil {
		return err
	}
	d, err := q.TicketPhotoGet(ctx, dbgen.TicketPhotoGetParams{ID: c.DocumentID, Customer: &acct.CustomerID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !d.FromCustomer) {
		return errBadLink
	}
	return err
}

// staffLinkPhotoUpload revalida, ao receber o arquivo, ticket.record.write no projeto e que a foto é da equipe.
func staffLinkPhotoUpload(ctx context.Context, q *dbgen.Queries, c storage.Claims) error {
	a, err := authorizeProject(ctx, q, "ticket.record.write")
	if errors.Is(err, errDenied) || errors.Is(err, authorization.ErrNoActiveMembership) {
		return errBadLink
	}
	if err != nil {
		return err
	}
	owner, member := a.filters()
	d, err := q.TicketPhotoGet(ctx, dbgen.TicketPhotoGetParams{ID: c.DocumentID, Owner: owner, Member: member})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && d.FromCustomer) {
		return errBadLink
	}
	return err
}

// staffLinkPhoto revalida o acesso da equipe ao chamado ao baixar.
func staffLinkPhoto(ctx context.Context, q *dbgen.Queries, c storage.Claims) (servedDoc, error) {
	a, err := authorizeProject(ctx, q, "ticket.record.read")
	if errors.Is(err, errDenied) {
		return servedDoc{}, errBadLink
	}
	if err != nil {
		return servedDoc{}, err
	}
	owner, member := a.filters()
	return photoLinkDocument(ctx, q, dbgen.TicketPhotoGetParams{ID: c.DocumentID, Owner: owner, Member: member})
}

func photoLinkDocument(ctx context.Context, q *dbgen.Queries, get dbgen.TicketPhotoGetParams) (servedDoc, error) {
	d, err := q.TicketPhotoGet(ctx, get)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && d.Status != "verified") {
		return servedDoc{}, errBadLink
	}
	if err != nil {
		return servedDoc{}, err
	}
	return servedDoc{name: d.OriginalName, contentType: d.ContentType, size: d.Size, key: d.StorageKey}, nil
}
