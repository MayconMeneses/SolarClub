package commercial

// Foto enviada pela equipe no chamado do portal (docs/adr/0043): mesmo caminho da foto do cliente (link de uso
// único, checksum, quarentena, verificação que remove metadados), com ticket.record.write no projeto.

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/storage"
)

func (h *Handlers) createTicketPhotoIntent(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	projectID, ticket, ok := ticketPath(w, r)
	if !ok {
		return
	}
	var req apitypes.TicketPhotoCreate
	if !decodeFull(w, r, &req, "original_name", "content_type", "size") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.ticket.photo_intent", ResourceType: "document", ResourceID: &id}
	var out apitypes.TicketPhotoIntent
	err := h.inProject(r, p, "ticket.record.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := q.TicketLock(ctx, dbgen.TicketLockParams{ProjectID: projectID, ID: ticket})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if cur.OpenedVia != string(apitypes.TicketChannelPortal) {
			return conflictError{"ticket_not_portal", "Só chamado aberto pelo portal recebe foto"}
		}
		name, err := h.photoIntentChecks(ctx, q, req, ticket, cur.Status, false)
		if err != nil {
			return err
		}
		oppID, err := q.DocProjectOpportunity(ctx, dbgen.DocProjectOpportunityParams{ProjectID: projectID})
		if err != nil {
			return err
		}
		expires := time.Now().Add(uploadTTL)
		if err := q.DocCreate(ctx, dbgen.DocCreateParams{ID: id, OpportunityID: oppID, Kind: "ticket_photo", OriginalName: name,
			ContentType: string(req.ContentType), DeclaredSize: req.Size, StorageKey: storage.Key(*p.TenantID, id),
			UploadedByMembershipID: a.membership, UploadExpiresAt: expires, TicketID: &ticket}); err != nil {
			return err
		}
		token := h.Storage.Signer.Sign(storage.Claims{Purpose: storage.PurposeTicketPhotoUpload, TenantID: *p.TenantID,
			UserID: p.UserID, DocumentID: id, Expires: expires})
		out = apitypes.TicketPhotoIntent{Id: id, ExpiresAt: expires.UTC(), UploadUrl: "/api/v1/storage/uploads/" + token}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) completeTicketPhoto(w http.ResponseWriter, r *http.Request) {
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
	var req apitypes.DocumentComplete
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	want, err := hex.DecodeString(req.Sha256)
	if err != nil || len(want) != 32 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido", httpserver.FieldError{Field: "sha256", Code: "invalid"})
		return
	}
	ev := audit.Event{Action: "project.ticket.photo", ResourceType: "document", ResourceID: &id}
	var out apitypes.Ticket
	mismatch := false
	err = database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, tx pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "ticket.record.write")
		if err != nil {
			return err
		}
		if err := reachProject(ctx, q, a, projectID); err != nil {
			return err
		}
		owner, member := a.filters()
		// Só foto do próprio lado: a equipe não conclui (nem recusa) foto do cliente.
		d, err := ticketPhoto(ctx, q, ticket, dbgen.TicketPhotoGetParams{ID: id, Project: &projectID, Owner: owner, Member: member})
		if err != nil {
			return err
		}
		if d.FromCustomer {
			return errNotFound
		}
		if mismatch, err = h.quarantinePhoto(ctx, q, tx, p, id, want, ev); err != nil {
			return err
		}
		if err := notifyTicket(ctx, q, ticket); err != nil {
			return err
		}
		out, err = oneTicket(ctx, q, projectID, ticket)
		return err
	})
	h.respondPhoto(w, r, p, ev, err, mismatch, out)
}
