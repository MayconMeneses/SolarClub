package commercial

// Portal do cliente (docs/adr/0031). Lado da equipe: convite, acesso e publicação de documento. Lado do cliente:
// resgate do convite (sem sessão) e as rotas de leitura do portal, montadas atrás de authn.PortalOnly.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/storage"
)

const inviteTTL = 72 * time.Hour

var (
	errInviteInvalid = errors.New("commercial: convite inválido")
	errEmailTaken    = errors.New("commercial: e-mail já cadastrado")
)

// MountPortal registra o resgate do convite (sem sessão: o token é a credencial) e as rotas do cliente.
func (h *Handlers) MountPortal(r chi.Router, portalSession func(http.Handler) http.Handler) {
	r.Post("/portal/invites/redeem", h.redeemPortalInvite)
	r.Group(func(r chi.Router) {
		r.Use(portalSession)
		r.Get("/portal/overview", h.getPortalOverview)
		r.Get("/portal/documents", h.listPortalDocuments)
		r.Post("/portal/documents/{documentId}/download-url", h.createPortalDownloadURL)
		r.Get("/portal/tickets", h.listPortalTickets)
		r.Post("/portal/tickets", h.openPortalTicket)
		r.Post("/portal/tickets/{ticketId}/messages", h.sendPortalTicketMessage)
		r.Post("/portal/tickets/{ticketId}/read", h.markPortalTicketRead)
		r.Post("/portal/tickets/{ticketId}/rating", h.ratePortalTicket)
		r.Post("/portal/tickets/{ticketId}/photos", h.createPortalPhotoIntent)
		r.Post("/portal/tickets/{ticketId}/photos/{photoId}/complete", h.completePortalPhoto)
		r.Post("/portal/tickets/{ticketId}/photos/{photoId}/download-url", h.createPortalPhotoDownloadURL)
	})
}

// --- Equipe ---------------------------------------------------------------------------------------------------

// authorizeTenantWide: estas ações não têm versão "self"; vendedor com o código em escopo próprio não convida.
func authorizeTenantWide(ctx context.Context, q *dbgen.Queries, code string) (access, error) {
	a, err := authorize(ctx, q, code)
	if err == nil && !a.tenantWide() {
		return access{}, errDenied
	}
	return a, err
}

func (h *Handlers) createPortalInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	customerID, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "customer.portal.invite", ResourceType: "customer_portal_invite", ResourceID: &id}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		h.respond(w, r, p, ev, err, nil)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	var out apitypes.PortalInviteCreated
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeTenantWide(ctx, q, "customer.portal.invite")
		if err != nil {
			return err
		}
		if _, err := q.GetCustomer(ctx, customerID); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		expires := time.Now().Add(inviteTTL)
		if err := q.PortalInviteCreate(ctx, dbgen.PortalInviteCreateParams{ID: id, CustomerID: customerID,
			TokenHash: authn.HashToken(token), CreatedByMembershipID: a.membership, ExpiresAt: expires}); err != nil {
			return err
		}
		// O token vai no fragmento: o navegador não o envia ao servidor nem em Referer.
		out = apitypes.PortalInviteCreated{Id: id, Url: "/convite#" + token, ExpiresAt: expires.UTC()}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) getPortalAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	customerID, ok := pathUUID(w, r, "customerId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.access.read", ResourceType: "customer", ResourceID: &customerID}
	out := apitypes.PortalAccess{Accounts: []apitypes.PortalAccount{}, Invites: []apitypes.PortalInvite{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := authorizeTenantWide(ctx, q, "customer.portal.invite"); err != nil {
			return err
		}
		if _, err := q.GetCustomer(ctx, customerID); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		accounts, err := q.PortalAccountList(ctx, customerID)
		if err != nil {
			return err
		}
		for _, a := range accounts {
			out.Accounts = append(out.Accounts, apitypes.PortalAccount{MembershipId: a.MembershipID, DisplayName: a.DisplayName,
				Email: a.EmailNormalized, Status: apitypes.PortalAccountStatus(a.Status), CreatedAt: a.CreatedAt})
		}
		invites, err := q.PortalInviteList(ctx, customerID)
		if err != nil {
			return err
		}
		now := time.Now()
		for _, i := range invites {
			out.Invites = append(out.Invites, apitypes.PortalInvite{Id: i.ID, Status: inviteStatus(i.RedeemedAt, i.RevokedAt, i.ExpiresAt, now),
				CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt, CreatedByName: i.CreatedByName})
		}
		return nil
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func inviteStatus(redeemed, revoked *time.Time, expires, now time.Time) apitypes.PortalInviteStatus {
	switch {
	case redeemed != nil:
		return apitypes.PortalInviteStatusRedeemed
	case revoked != nil:
		return apitypes.PortalInviteStatusRevoked
	case !expires.After(now):
		return apitypes.PortalInviteStatusExpired
	}
	return apitypes.PortalInviteStatusPending
}

func (h *Handlers) revokePortalInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "inviteId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.invite.revoke", ResourceType: "customer_portal_invite", ResourceID: &id}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := authorizeTenantWide(ctx, q, "customer.portal.invite"); err != nil {
			return err
		}
		if _, err := q.PortalInviteRevoke(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.PortalInviteCustomer(ctx, id); errors.Is(err, pgx.ErrNoRows) {
				return errNotFound
			} else if err != nil {
				return err
			}
			return conflictError{"invite_final", "Este convite já foi usado ou revogado"}
		} else if err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { w.WriteHeader(http.StatusNoContent) })
}

func (h *Handlers) publishDocumentToCustomer(w http.ResponseWriter, r *http.Request) {
	h.setCustomerPublication(w, r, true)
}

func (h *Handlers) unpublishDocumentFromCustomer(w http.ResponseWriter, r *http.Request) {
	h.setCustomerPublication(w, r, false)
}

func (h *Handlers) setCustomerPublication(w http.ResponseWriter, r *http.Request, publish bool) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "documentId")
	if !ok {
		return
	}
	action := "document.customer.unpublish"
	if publish {
		action = "document.customer.publish"
	}
	ev := audit.Event{Action: action, ResourceType: "document", ResourceID: &id}
	var out apitypes.Document
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeTenantWide(ctx, q, "document.customer.publish")
		if err != nil {
			return err
		}
		d, err := reachDocument(ctx, q, a, id)
		if err != nil {
			return err
		}
		var n int64
		if publish {
			if d.Status != "verified" {
				return conflictError{"document_not_ready", "O documento ainda não foi verificado"}
			}
			n, err = q.DocPublishToCustomer(ctx, dbgen.DocPublishToCustomerParams{ID: id, MembershipID: a.membership})
		} else {
			n, err = q.DocUnpublishFromCustomer(ctx, id)
		}
		if err != nil {
			return err
		}
		if n > 0 {
			customer, err := q.PortalCustomerOfOpportunity(ctx, d.OpportunityID)
			if err != nil {
				return err
			}
			if err := notifyPortal(ctx, q, customer); err != nil {
				return err
			}
		}
		if d, err = reachDocument(ctx, q, a, id); err != nil {
			return err
		}
		out = documentDTO(d)
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// --- Resgate do convite (sem sessão) ---------------------------------------------------------------------------

func (h *Handlers) redeemPortalInvite(w http.ResponseWriter, r *http.Request) {
	var req apitypes.PortalInviteRedeem
	if !httpserver.DecodeJSON(w, r, &req) {
		return
	}
	reqID := httpserver.RequestID(r.Context())
	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.DisplayName)
	if len(req.Token) < 20 || len(req.Token) > 100 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido")
		return
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 120 {
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", "Dados inválidos",
			httpserver.FieldError{Field: "display_name", Code: "invalid_length"})
		return
	}
	if len(email) < 3 || len(email) > 320 || strings.Count(email, "@") != 1 || strings.ContainsAny(email, " \t\r\n") {
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", "Dados inválidos",
			httpserver.FieldError{Field: "email", Code: "invalid_email"})
		return
	}
	if err := authn.ValidatePolicy(req.Password); err != nil {
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", "Dados inválidos",
			httpserver.FieldError{Field: "password", Code: "weak_password"})
		return
	}
	if ok, retry := h.RedeemByIP.Allow("redeem:" + redeemClientIP(r)); !ok {
		h.securityEvent(r, audit.SecurityEvent{Type: "portal.invite.rate_limited", Outcome: "denied", RequestID: reqID})
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "too_many_attempts", "Muitas tentativas. Aguarde e tente de novo.")
		return
	}
	tokenHash := authn.HashToken(req.Token)
	var inviteID, tenantID uuid.UUID
	err := database.InAnonymousTx(r.Context(), h.Pool, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT invite_id, tenant_id FROM portal_find_invite($1)", tokenHash).Scan(&inviteID, &tenantID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		h.inviteInvalid(w, r, "unknown_token")
		return
	}
	if err != nil {
		h.redeemFail(w, r, "buscar convite", err)
		return
	}
	// Por convite, além do IP: sem isto, um link válido e redes trocadas testariam à vontade se um e-mail já tem conta.
	if ok, retry := h.RedeemByInvite.Allow("redeem-invite:" + inviteID.String()); !ok {
		h.securityEvent(r, audit.SecurityEvent{Type: "portal.invite.rate_limited", Outcome: "denied", RequestID: reqID})
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "too_many_attempts", "Muitas tentativas. Aguarde e tente de novo.")
		return
	}
	pwHash, err := h.Hasher.Hash(r.Context(), req.Password)
	if err != nil && r.Context().Err() != nil {
		httpserver.WriteProblem(w, r, http.StatusServiceUnavailable, "busy", "Serviço ocupado. Tente de novo em instantes.")
		return
	}
	if err != nil {
		h.redeemFail(w, r, "hash da senha", err)
		return
	}
	userID, membershipID := mustV7(), mustV7()
	err = database.InTenantTx(r.Context(), h.Pool, tenantID, userID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		inv, err := q.PortalInviteLock(ctx, dbgen.PortalInviteLockParams{ID: inviteID, TokenHash: tokenHash})
		if errors.Is(err, pgx.ErrNoRows) {
			return errInviteInvalid
		}
		if err != nil {
			return err
		}
		if inv.RedeemedAt != nil || inv.RevokedAt != nil || !inv.ExpiresAt.After(time.Now()) {
			return errInviteInvalid
		}
		if err := q.CreateUser(ctx, dbgen.CreateUserParams{ID: userID, EmailNormalized: email, DisplayName: name,
			PasswordHash: &pwHash, Status: "active"}); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return errEmailTaken
			}
			return err
		}
		if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: membershipID, UserID: userID, Status: "active"}); err != nil {
			return err
		}
		role, err := q.GetSystemRoleByKey(ctx, "customer")
		if err != nil {
			return err
		}
		if _, err := q.AssignRole(ctx, dbgen.AssignRoleParams{ID: mustV7(), MembershipID: membershipID, RoleID: role.ID,
			ScopeType: "tenant"}); err != nil {
			return err
		}
		if err := q.PortalAccountCreate(ctx, dbgen.PortalAccountCreateParams{MembershipID: membershipID,
			CustomerID: inv.CustomerID, InviteID: inviteID}); err != nil {
			return err
		}
		if err := q.PortalInviteMarkRedeemed(ctx, dbgen.PortalInviteMarkRedeemedParams{ID: inviteID, MembershipID: &membershipID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{ActorUserID: userID, Action: "customer.portal.invite.redeem",
			ResourceType: "customer_portal_invite", ResourceID: &inviteID, Outcome: "success", RequestID: reqID})
	})
	switch {
	case errors.Is(err, errInviteInvalid):
		h.inviteInvalid(w, r, "invite_unusable")
	case errors.Is(err, errEmailTaken):
		httpserver.WriteProblem(w, r, http.StatusConflict, "email_taken",
			"Este e-mail já tem conta. Use outro e-mail ou fale com a empresa.")
	case err != nil:
		h.redeemFail(w, r, "resgatar convite", err)
	default:
		h.securityEvent(r, audit.SecurityEvent{Type: "portal.invite.redeemed", Outcome: "success", UserID: &userID, RequestID: reqID})
		w.WriteHeader(http.StatusCreated)
	}
}

// inviteInvalid: inexistente, vencido, usado ou revogado recebem a mesma resposta.
func (h *Handlers) inviteInvalid(w http.ResponseWriter, r *http.Request, reason string) {
	h.securityEvent(r, audit.SecurityEvent{Type: "portal.invite.invalid", Outcome: "denied", ReasonCode: reason,
		RequestID: httpserver.RequestID(r.Context())})
	httpserver.WriteProblem(w, r, http.StatusGone, "invite_invalid", "Convite inválido ou vencido. Peça um novo à empresa.")
}

func (h *Handlers) redeemFail(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.Log.ErrorContext(r.Context(), op, "request_id", httpserver.RequestID(r.Context()), "err", err)
	httpserver.Internal(w, r)
}

func (h *Handlers) securityEvent(r *http.Request, ev audit.SecurityEvent) {
	if err := audit.RecordSecurity(r.Context(), h.Pool, ev); err != nil {
		h.Log.ErrorContext(r.Context(), "gravar evento de segurança", "request_id", httpserver.RequestID(r.Context()),
			"event_type", ev.Type, "err", err)
	}
}

// redeemClientIP usa só RemoteAddr, como o login.
func redeemClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// --- Cliente --------------------------------------------------------------------------------------------------

// portalAccount confere, dentro da transação, a permissão e a conta de portal do membership ativo. O cliente sai
// do banco, não da sessão; se divergir da sessão, nega.
func portalAccount(ctx context.Context, q *dbgen.Queries, p *authn.Principal) (dbgen.PortalAccountCustomerRow, error) {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return dbgen.PortalAccountCustomerRow{}, errDenied
	}
	if err != nil {
		return dbgen.PortalAccountCustomerRow{}, err
	}
	if !g.Allows("customer.portal.read", authorization.ScopeSelf) {
		return dbgen.PortalAccountCustomerRow{}, errDenied
	}
	acct, err := q.PortalAccountCustomer(ctx, g.MembershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return acct, errDenied
	}
	if err != nil {
		return acct, err
	}
	if p.PortalCustomerID == nil || *p.PortalCustomerID != acct.CustomerID {
		return acct, errDenied
	}
	return acct, nil
}

// portalOverview: projetos do cliente, com a situação da instalação e os equipamentos que ele pode apontar.
func portalOverview(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow) (apitypes.PortalOverview, error) {
	rows, err := q.PortalProjects(ctx, acct.CustomerID)
	if err != nil {
		return apitypes.PortalOverview{}, err
	}
	assets, err := q.PortalAssets(ctx, acct.CustomerID)
	if err != nil {
		return apitypes.PortalOverview{}, err
	}
	out := apitypes.PortalOverview{TenantName: acct.TenantName, CustomerName: acct.CustomerName, Projects: []apitypes.PortalProject{}}
	for _, x := range rows {
		pp := apitypes.PortalProject{Id: x.ID, Code: x.Code, Name: x.Name, InstallationCompletedAt: x.CompletedAt,
			Assets: []apitypes.TicketAsset{}}
		for _, a := range assets {
			if a.ProjectID == x.ID {
				pp.Assets = append(pp.Assets, apitypes.TicketAsset{Id: a.ID, Kind: apitypes.AssetKind(a.Kind),
					Manufacturer: a.Manufacturer, Serial: a.Serial})
			}
		}
		if x.InstallationStatus != "" { // sem instalação (ou só canceladas): null
			s := apitypes.PortalProjectInstallationStatus(x.InstallationStatus)
			pp.InstallationStatus = &s
		}
		out.Projects = append(out.Projects, pp)
	}
	return out, nil
}

// portalDocuments: só o que a empresa publicou para o cliente.
func portalDocuments(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow) ([]apitypes.PortalDocument, error) {
	out := []apitypes.PortalDocument{}
	rows, err := q.PortalDocuments(ctx, acct.CustomerID)
	for _, d := range rows {
		var size int64
		if d.Size != nil {
			size = *d.Size
		}
		out = append(out, apitypes.PortalDocument{Id: d.ID, Kind: apitypes.DocumentKind(d.Kind),
			OriginalName: d.OriginalName, ContentType: apitypes.DocumentContentType(d.ContentType), Size: size,
			PublishedAt: d.PublishedAt, ProjectName: d.ProjectName})
	}
	return out, err
}

func (h *Handlers) getPortalOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.read", ResourceType: "customer"}
	var out apitypes.PortalOverview
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		out, err = portalOverview(ctx, q, acct)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) listPortalDocuments(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.document.list", ResourceType: "document"}
	out := apitypes.PortalDocumentList{Items: []apitypes.PortalDocument{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		out.Items, err = portalDocuments(ctx, q, acct)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) createPortalDownloadURL(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || h.documentsOff(w, r) {
		return
	}
	id, ok := pathUUID(w, r, "documentId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.document.download_url", ResourceType: "document", ResourceID: &id}
	var out apitypes.DownloadUrl
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		if _, err := q.PortalDocumentGet(ctx, dbgen.PortalDocumentGetParams{ID: id, CustomerID: acct.CustomerID}); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		expires := time.Now().Add(downloadTTL)
		token := h.Storage.Signer.Sign(storage.Claims{Purpose: storage.PurposeCustomerDownload, TenantID: *p.TenantID,
			UserID: p.UserID, DocumentID: id, Expires: expires})
		out = apitypes.DownloadUrl{Url: "/api/v1/storage/downloads/" + token, ExpiresAt: expires.UTC()}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// portalLinkDocument revalida, ao baixar, a conta de portal, o cliente e a publicação: retirar a publicação corta o
// download na hora, mesmo com link ainda válido.
func portalLinkDocument(ctx context.Context, q *dbgen.Queries, c storage.Claims) (servedDoc, error) {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return servedDoc{}, errBadLink
	}
	if err != nil {
		return servedDoc{}, err
	}
	if !g.Allows("customer.portal.read", authorization.ScopeSelf) {
		return servedDoc{}, errBadLink
	}
	acct, err := q.PortalAccountCustomer(ctx, g.MembershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return servedDoc{}, errBadLink
	}
	if err != nil {
		return servedDoc{}, err
	}
	d, err := q.PortalDocumentGet(ctx, dbgen.PortalDocumentGetParams{ID: c.DocumentID, CustomerID: acct.CustomerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return photoLinkDocument(ctx, q, dbgen.TicketPhotoGetParams{ID: c.DocumentID, Customer: &acct.CustomerID})
	}
	if err != nil {
		return servedDoc{}, err
	}
	return servedDoc{name: d.OriginalName, contentType: d.ContentType, size: d.Size, key: d.StorageKey}, nil
}
