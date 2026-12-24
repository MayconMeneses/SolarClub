package commercial

// Chamados do portal (docs/adr/0032). O cliente abre chamado em projeto dele e conversa com a equipe; a equipe responde
// pela tela do projeto. O cliente só recebe o que sai de portalTickets: estado simplificado, o próprio texto e as
// mensagens escritas para ele.

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

const (
	portalActiveTicketsMax = 10
	portalFirstAction      = "Responder ao cliente"
)

func (h *Handlers) listPortalTickets(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	ev := audit.Event{Action: "customer.portal.ticket.list", ResourceType: "service_ticket"}
	out := apitypes.PortalTicketList{Items: []apitypes.PortalTicket{}}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		out.Items, err = portalTickets(ctx, q, acct, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

func (h *Handlers) openPortalTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || !h.portalWriteAllowed(w, r, p) {
		return
	}
	var req apitypes.PortalTicketCreate
	if !decodeFull(w, r, &req, "project_id", "title", "description") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "customer.portal.ticket.open", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.PortalTicket
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, member, err := portalWriter(ctx, q, p)
		if err != nil {
			return err
		}
		mine, err := q.PortalProjectOK(ctx, dbgen.PortalProjectOKParams{ID: req.ProjectId, CustomerID: acct.CustomerID})
		if err != nil {
			return err
		}
		if !mine {
			return errNotFound
		}
		if req.AssetId != nil {
			assets, err := q.PortalAssets(ctx, acct.CustomerID)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(assets, func(a dbgen.PortalAssetsRow) bool {
				return a.ID == *req.AssetId && a.ProjectID == req.ProjectId
			}) {
				return invalidError{"asset_id", "not_found"}
			}
		}
		title, desc, err := ticketText(req.Title, req.Description)
		if err != nil {
			return err
		}
		active, err := q.PortalTicketsActiveCount(ctx, acct.CustomerID)
		if err != nil {
			return err
		}
		if active >= portalActiveTicketsMax {
			return conflictError{"ticket_limit", "Há muitos chamados em aberto. Aguarde a equipe responder."}
		}
		today, err := q.TenantToday(ctx)
		if err != nil {
			return err
		}
		// Chamado ativo sempre tem próxima ação com data (ADR 0026): aqui, responder até amanhã.
		next, due := portalFirstAction, pgtype.Date{Time: today.Time.AddDate(0, 0, 1), Valid: true}
		if err := q.TicketCreate(ctx, dbgen.TicketCreateParams{ID: id, ProjectID: req.ProjectId, AssetID: req.AssetId, Title: title, Description: desc,
			OpenedVia: string(apitypes.TicketChannelPortal), Priority: "normal", NextAction: &next, NextActionDue: due,
			CreatedByMembershipID: member}); err != nil {
			return err
		}
		if err := logTicketEvent(ctx, q, dbgen.TicketEventParams{ID: mustV7(), TicketID: id, Kind: "opened", ActorMembershipID: member}); err != nil {
			return err
		}
		if out, err = onePortalTicket(ctx, q, acct, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) sendPortalTicketMessage(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || !h.portalWriteAllowed(w, r, p) {
		return
	}
	id, ok := pathUUID(w, r, "ticketId")
	if !ok {
		return
	}
	var req apitypes.TicketMessageCreate
	if !decodeFull(w, r, &req, "body") {
		return
	}
	ev := audit.Event{Action: "customer.portal.ticket.message", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.PortalTicket
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, member, err := portalWriter(ctx, q, p)
		if err != nil {
			return err
		}
		cur, err := q.PortalTicketLock(ctx, dbgen.PortalTicketLockParams{ID: id, CustomerID: acct.CustomerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		news, err := portalNews(ctx, q, id, member)
		if err != nil {
			return err
		}
		if err := sendMessage(ctx, q, id, member, cur.Status, true, req.Body); err != nil {
			return err
		}
		// Quem responde leu a conversa: marca até a própria mensagem, a última do chamado (ADR 0039). Novidade de visita
		// não some assim (ADR 0044): a visita cancelada sai da lista, e o aviso é o único lugar que conta ao cliente.
		if !hasVisitNews(news) {
			if err := q.PortalTicketMarkRead(ctx, dbgen.PortalTicketMarkReadParams{MembershipID: member, TicketID: id,
				UpTo: time.Now().Add(time.Hour)}); err != nil {
				return err
			}
		}
		if out, err = onePortalTicket(ctx, q, acct, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// markPortalTicketRead marca, para esta conta, as respostas como lidas até a última mensagem que a tela mostrou
// (ADR 0039). Não gasta o limite de envios: ler não inunda a equipe.
func (h *Handlers) markPortalTicketRead(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "ticketId")
	if !ok {
		return
	}
	var req apitypes.PortalTicketRead
	if !decodeFull(w, r, &req, "read_up_to") {
		return
	}
	ev := audit.Event{Action: "customer.portal.ticket.read", ResourceType: "service_ticket", ResourceID: &id}
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, err := portalAccount(ctx, q, p)
		if err != nil {
			return err
		}
		if _, err := q.PortalTicketLock(ctx, dbgen.PortalTicketLockParams{ID: id, CustomerID: acct.CustomerID}); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return err
		}
		if err := q.PortalTicketMarkRead(ctx, dbgen.PortalTicketMarkReadParams{MembershipID: acct.MembershipID, TicketID: id,
			UpTo: req.ReadUpTo}); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { w.WriteHeader(http.StatusNoContent) })
}

// ratePortalTicket: o cliente avalia o atendimento de um chamado resolvido (ADR 0040). Uma avaliação por chamado,
// de qualquer conta do cliente; ela não muda.
func (h *Handlers) ratePortalTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok || !h.portalWriteAllowed(w, r, p) {
		return
	}
	id, ok := pathUUID(w, r, "ticketId")
	if !ok {
		return
	}
	var req apitypes.TicketRatingCreate
	if !decodeFull(w, r, &req, "score") {
		return
	}
	ev := audit.Event{Action: "customer.portal.ticket.rate", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.PortalTicket
	err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		acct, member, err := portalWriter(ctx, q, p)
		if err != nil {
			return err
		}
		cur, err := q.PortalTicketLock(ctx, dbgen.PortalTicketLockParams{ID: id, CustomerID: acct.CustomerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if !closedTicket(cur.Status) {
			return conflictError{"ticket_not_resolved", "Só dá para avaliar depois que o chamado for resolvido"}
		}
		if req.Score < 1 || req.Score > 5 {
			return invalidError{"score", "out_of_range"}
		}
		comment, err := optionalText("comment", req.Comment, 1000)
		if err != nil {
			return err
		}
		n, err := q.TicketRatingCreate(ctx, dbgen.TicketRatingCreateParams{TicketID: id, AuthorMembershipID: member,
			Score: int16(req.Score), Comment: comment})
		if err != nil {
			return err
		}
		if n == 0 {
			return conflictError{"already_rated", "Este atendimento já foi avaliado"}
		}
		if err := notifyTicket(ctx, q, id); err != nil {
			return err
		}
		if out, err = onePortalTicket(ctx, q, acct, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// ratingOut monta a avaliação a partir das colunas do LEFT JOIN; sem avaliação, null.
func ratingOut(score *int16, comment *string, created, resolved *time.Time) *apitypes.TicketRating {
	if score == nil || created == nil || resolved == nil {
		return nil
	}
	return &apitypes.TicketRating{Score: int(*score), Comment: comment, CreatedAt: *created, ResolvedAt: *resolved}
}

// sendTicketMessage é a resposta da equipe. O cliente lê.
func (h *Handlers) sendTicketMessage(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, id, ok := ticketPath(w, r)
	if !ok {
		return
	}
	var req apitypes.TicketMessageCreate
	if !decodeFull(w, r, &req, "body") {
		return
	}
	ev := audit.Event{Action: "project.ticket.message", ResourceType: "service_ticket", ResourceID: &id}
	var out apitypes.Ticket
	err := h.inProject(r, p, "ticket.record.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := q.TicketLock(ctx, dbgen.TicketLockParams{ProjectID: projectID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if cur.OpenedVia != string(apitypes.TicketChannelPortal) {
			return conflictError{"ticket_not_portal", "Só chamado aberto pelo portal tem conversa com o cliente"}
		}
		if err := sendMessage(ctx, q, id, a.membership, cur.Status, false, req.Body); err != nil {
			return err
		}
		if out, err = oneTicket(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

// sendMessage exige o chamado já travado: resolver ao mesmo tempo espera.
func sendMessage(ctx context.Context, q *dbgen.Queries, ticket, author uuid.UUID, status string, fromCustomer bool, text string) error {
	if closedTicket(status) {
		return conflictError{"ticket_not_active", "Chamado resolvido não recebe mensagem"}
	}
	body, err := requiredText("body", text, 2000)
	if err != nil {
		return err
	}
	if err := q.TicketMessageCreate(ctx, dbgen.TicketMessageCreateParams{ID: mustV7(), TicketID: ticket,
		AuthorMembershipID: author, FromCustomer: fromCustomer, Body: body}); err != nil {
		return err
	}
	return notifyTicket(ctx, q, ticket)
}

// portalWriter: conta de portal com permissão de chamado; devolve também o membership, autor do que for gravado.
func portalWriter(ctx context.Context, q *dbgen.Queries, p *authn.Principal) (dbgen.PortalAccountCustomerRow, uuid.UUID, error) {
	acct, err := portalAccount(ctx, q, p)
	if err != nil {
		return acct, uuid.UUID{}, err
	}
	g, err := authorization.Load(ctx, q)
	if err != nil {
		return acct, uuid.UUID{}, err
	}
	if !g.Allows("customer.portal.ticket", authorization.ScopeSelf) {
		return acct, uuid.UUID{}, errDenied
	}
	return acct, g.MembershipID, nil
}

// portalWriteAllowed limita os envios por conta, para uma conta de cliente não inundar a equipe.
func (h *Handlers) portalWriteAllowed(w http.ResponseWriter, r *http.Request, p *authn.Principal) bool {
	ok, retry := h.PortalWrites.Allow("portal-write:" + p.UserID.String())
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpserver.WriteProblem(w, r, http.StatusTooManyRequests, "too_many_attempts", "Muitos envios. Aguarde e tente de novo.")
	}
	return ok
}

// NewPortalWriteLimiter: 20 envios (chamados e mensagens) a cada 10 minutos por conta.
func NewPortalWriteLimiter() *authn.Limiter { return authn.NewLimiter(20, 10*time.Minute) }

// NewRedeemByInviteLimiter: 5 tentativas de resgate por convite a cada hora (ADR 0038). Quem recebe o link de verdade
// acerta na primeira ou na segunda; o resto é teste de e-mail.
func NewRedeemByInviteLimiter() *authn.Limiter { return authn.NewLimiter(5, time.Hour) }

// portalTickets: o que a conta vê. "unread" é desta conta (ADR 0039), não do cliente.
func portalTickets(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow, only *uuid.UUID) ([]apitypes.PortalTicket, error) {
	rows, err := q.PortalTickets(ctx, dbgen.PortalTicketsParams{CustomerID: acct.CustomerID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.PortalTicket, 0, len(rows))
	for _, t := range rows {
		x := apitypes.PortalTicket{Id: t.ID, ProjectId: t.ProjectID, ProjectName: t.ProjectName, Title: t.Title,
			Description: t.Description, Status: portalStatus(t.Status), CreatedAt: t.CreatedAt, Messages: []apitypes.PortalTicketMessage{},
			Rating: ratingOut(t.RatingScore, t.RatingComment, t.RatingCreatedAt, t.RatingResolvedAt)}
		if t.AssetID != nil && t.AssetKind != nil && t.AssetManufacturer != nil && t.AssetSerial != nil {
			x.Asset = &apitypes.TicketAsset{Id: *t.AssetID, Kind: apitypes.AssetKind(*t.AssetKind),
				Manufacturer: *t.AssetManufacturer, Serial: *t.AssetSerial}
		}
		if x.News, err = portalNews(ctx, q, t.ID, acct.MembershipID); err != nil {
			return nil, err
		}
		x.Unread = len(x.News) > 0
		if x.Photos, err = ticketPhotos(ctx, q, t.ID); err != nil {
			return nil, err
		}
		visits, err := q.PortalTicketVisits(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		x.Visits = make([]apitypes.PortalVisit, 0, len(visits))
		for _, v := range visits {
			x.Visits = append(x.Visits, apitypes.PortalVisit{ScheduledDate: *apiDate(v.ScheduledDate),
				Period: apitypes.VisitPeriod(v.Period), Status: apitypes.PortalVisitStatus(v.Status)})
		}
		msgs, err := q.TicketMessages(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			x.Messages = append(x.Messages, apitypes.PortalTicketMessage{FromCustomer: m.FromCustomer, Body: m.Body, CreatedAt: m.CreatedAt})
		}
		out = append(out, x)
	}
	return out, nil
}

// portalNews: o que a empresa fez no chamado e esta conta ainda não marcou como visto (ADR 0044), do mais antigo ao novo.
func portalNews(ctx context.Context, q *dbgen.Queries, ticket, membership uuid.UUID) ([]apitypes.PortalTicketNews, error) {
	rows, err := q.PortalTicketNews(ctx, dbgen.PortalTicketNewsParams{TicketID: ticket, MembershipID: membership})
	if err != nil {
		return nil, err
	}
	out := make([]apitypes.PortalTicketNews, 0, len(rows))
	for _, n := range rows {
		x := apitypes.PortalTicketNews{Kind: apitypes.PortalTicketNewsKind(n.Kind), HappenedAt: n.HappenedAt}
		if d := apiDate(n.ScheduledDate); d != nil {
			x.Visit = &apitypes.PortalNewsVisit{ScheduledDate: *d, Period: apitypes.VisitPeriod(n.Period)}
		}
		out = append(out, x)
	}
	return out, nil
}

func hasVisitNews(news []apitypes.PortalTicketNews) bool {
	for _, n := range news {
		if n.Visit != nil {
			return true
		}
	}
	return false
}

func onePortalTicket(ctx context.Context, q *dbgen.Queries, acct dbgen.PortalAccountCustomerRow, id uuid.UUID) (apitypes.PortalTicket, error) {
	list, err := portalTickets(ctx, q, acct, &id)
	if err != nil {
		return apitypes.PortalTicket{}, err
	}
	if len(list) != 1 {
		return apitypes.PortalTicket{}, errNotFound
	}
	return list[0], nil
}

// portalStatus esconde a organização interna (triagem, atribuição, espera de peça).
func portalStatus(s string) apitypes.PortalTicketStatus {
	switch s {
	case "open", "triaged":
		return apitypes.PortalTicketStatusReceived
	case "waiting_customer":
		return apitypes.PortalTicketStatusWaitingCustomer
	case "resolved", "closed":
		return apitypes.PortalTicketStatusResolved
	default:
		return apitypes.PortalTicketStatusInProgress
	}
}
