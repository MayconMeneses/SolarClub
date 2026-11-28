package app_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/app"
	"integradoras/api/internal/modules/identity"
	"integradoras/api/internal/platform/database"
)

// addMember cria mais um usuário vendedor na empresa e devolve o membership (alvo de revogação nos testes).
func addMember(t *testing.T, f tenantFixture) uuid.UUID {
	t.Helper()
	userID := uuid.Must(uuid.NewV7())
	err := database.InTenantTx(context.Background(), env.AppPool, f.ID, f.OwnerUser, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		return q.CreateUser(ctx, dbgen.CreateUserParams{ID: userID, EmailNormalized: "extra+" + userID.String() + "@exemplo.test", DisplayName: "Extra", Status: "active"})
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := identity.AddExistingUser(context.Background(), env.AppPool, f.ID, f.OwnerUser, userID, "seller")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func revoke(t *testing.T, c *client, membership uuid.UUID) {
	t.Helper()
	if res, body := c.do(http.MethodPost, "/api/v1/members/"+membership.String()+"/revoke", nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revogar: %d %s", res.StatusCode, body)
	}
}

// Quem pode ver membros na mesma empresa recebe o aviso; vendedor e outra empresa não recebem nada.
func TestStreamDeliversOnlyOwnTenantAndPermittedEvents(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a, b := newTenant(t, "Solar SSE A"), newTenant(t, "Solar SSE B")
	victim := addMember(t, a)

	owner, seller, other, admin := s.newClient(), s.newClient(), s.newClient(), s.newClient()
	owner.login(a.OwnerEmail, ownerPassword)
	seller.login(a.SellerEmail, sellerPassword)
	other.login(b.OwnerEmail, ownerPassword)
	admin.login(a.AdminEmail, adminPassword)
	ownerStream, sellerStream, otherStream := owner.openStream(""), seller.openStream(""), other.openStream("")

	revoke(t, admin, victim)

	ev, ok := ownerStream.next(t, 3*time.Second)
	if !ok || ev.Type != "tenant.member.revoked" || ev.Data.AggregateID != victim.String() || ev.ID != strconv.FormatInt(ev.Data.Seq, 10) {
		t.Fatalf("proprietário deveria receber o aviso da revogação: %+v (recebido=%v)", ev, ok)
	}
	if ev, ok := sellerStream.next(t, time.Second); ok {
		t.Fatalf("vendedor (sem tenant.member.read) recebeu %+v", ev)
	}
	if ev, ok := otherStream.next(t, time.Second); ok {
		t.Fatalf("outra empresa recebeu aviso de A: %+v", ev)
	}
}

// endsWithSessionChanged: o último evento antes do fim é session.changed (o cliente não depende de perceber o
// fechamento da conexão) e a conexão fecha em seguida.
func endsWithSessionChanged(t *testing.T, st *sseConn) {
	t.Helper()
	ev, ok := st.next(t, 2*time.Second)
	if !ok || ev.Type != "session.changed" {
		t.Fatalf("esperava session.changed antes do fim: %+v (recebido=%v)", ev, ok)
	}
	if !st.closedWithin(2 * time.Second) {
		t.Fatal("stream continuou aberto depois de session.changed")
	}
}

func TestStreamEndsWithSession(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar SSE Fim")

	t.Run("logout", func(t *testing.T) {
		c := s.newClient()
		c.login(a.AdminEmail, adminPassword)
		st := c.openStream("")
		if res, _ := c.do(http.MethodPost, "/api/v1/auth/logout", nil); res.StatusCode != http.StatusNoContent {
			t.Fatalf("logout: %d", res.StatusCode)
		}
		endsWithSessionChanged(t, st)
	})
	t.Run("membro revogado", func(t *testing.T) {
		seller, owner := s.newClient(), s.newClient()
		seller.login(a.SellerEmail, sellerPassword)
		owner.login(a.OwnerEmail, ownerPassword)
		st := seller.openStream("")
		revoke(t, owner, a.SellerMember)
		endsWithSessionChanged(t, st)
	})
	t.Run("troca de empresa gira o token e encerra o stream antigo", func(t *testing.T) {
		b := newTenant(t, "Solar SSE Outra")
		if _, err := identity.AddExistingUser(context.Background(), env.AppPool, b.ID, b.OwnerUser, a.OwnerUser, "seller"); err != nil {
			t.Fatal(err)
		}
		c := s.newClient()
		c.login(a.OwnerEmail, ownerPassword)
		if res, _ := c.do(http.MethodPost, "/api/v1/tenants/"+a.ID.String()+"/select", nil); res.StatusCode != http.StatusOK {
			t.Fatalf("selecionar A: %d", res.StatusCode)
		}
		var info struct {
			CsrfToken string `json:"csrf_token"`
		}
		_, body := c.do(http.MethodGet, "/api/v1/auth/session", nil)
		mustJSON(t, body, &info)
		c.csrf = info.CsrfToken
		st := c.openStream("")
		if res, _ := c.do(http.MethodPost, "/api/v1/tenants/"+b.ID.String()+"/select", nil); res.StatusCode != http.StatusOK {
			t.Fatalf("selecionar B: %d", res.StatusCode)
		}
		endsWithSessionChanged(t, st)
	})
}

func TestStreamResumesFromLastEventID(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar SSE Retomada")
	victim := addMember(t, a)
	owner := s.newClient()
	owner.login(a.OwnerEmail, ownerPassword)
	first := owner.openStream("")
	revoke(t, owner, victim)
	ev, ok := first.next(t, 3*time.Second)
	if !ok {
		t.Fatal("primeiro stream não recebeu o evento")
	}
	first.cancel()
	resumed := owner.openStream(strconv.FormatInt(ev.Data.Seq-1, 10))
	again, ok := resumed.next(t, 2*time.Second)
	if !ok || again.Data.Seq != ev.Data.Seq {
		t.Fatalf("retomada com Last-Event-ID deveria reentregar o seq %d: %+v", ev.Data.Seq, again)
	}
	fresh := owner.openStream("")
	if ev, ok := fresh.next(t, time.Second); ok {
		t.Fatalf("sem Last-Event-ID não deveria reenviar histórico: %+v", ev)
	}
}

// O NOTIFY só acorda: não leva nada da empresa (qualquer ouvinte do canal o recebe).
func TestOutboxNotifyCarriesNoPayload(t *testing.T) {
	newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar SSE Notify")
	listener, err := pgx.Connect(t.Context(), env.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close(context.Background())
	if _, err := listener.Exec(t.Context(), "LISTEN outbox_events"); err != nil {
		t.Fatal(err)
	}
	err = database.InTenantTx(context.Background(), env.AppPool, a.ID, a.OwnerUser, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		_, err := q.InsertOutboxEvent(ctx, dbgen.InsertOutboxEventParams{ID: uuid.Must(uuid.NewV7()), EventType: "tenant.member.revoked",
			AggregateType: "tenant_membership", AggregateID: a.SellerMember, Payload: []byte(`{}`)})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	n, err := listener.WaitForNotification(ctx)
	if err != nil {
		t.Fatalf("NOTIFY não chegou: %v", err)
	}
	if n.Payload != "" {
		t.Fatalf("NOTIFY carregou conteúdo: %q", n.Payload)
	}
}

// Shutdown do servidor encerra streams abertos em vez de esperar o prazo.
func TestShutdownClosesOpenStreams(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar SSE Shutdown")
	c := s.newClient()
	c.login(a.OwnerEmail, ownerPassword)
	st := c.openStream("")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if err := s.srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown com stream aberto: %v", err)
	}
	if !st.closedWithin(time.Second) || time.Since(start) > 3*time.Second {
		t.Fatalf("shutdown demorou %s ou deixou o stream aberto", time.Since(start))
	}
	// Shutdown não é mudança de sessão: sem session.changed, o navegador reconecta sozinho em outra instância.
	if ev, ok := st.next(t, 10*time.Millisecond); ok {
		t.Fatalf("shutdown enviou evento %+v", ev)
	}
}

// Abrir e reconectar o stream não renova a inatividade da sessão (só requisição real renova).
func TestStreamDoesNotRenewIdleTimeout(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar SSE Inatividade")
	c := s.newClient()
	c.login(a.OwnerEmail, ownerPassword)
	conn, err := pgx.Connect(t.Context(), env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	// Última atividade há 2 min (passou o intervalo mínimo de renovação) e inatividade vencendo em 5 min.
	if _, err := conn.Exec(t.Context(), `UPDATE auth_sessions SET last_seen_at = now() - interval '2 minutes',
		idle_expires_at = now() + interval '5 minutes' WHERE user_id = $1`, a.OwnerUser); err != nil {
		t.Fatal(err)
	}
	var before, after time.Time
	read := func(dst *time.Time) {
		if err := conn.QueryRow(t.Context(), "SELECT idle_expires_at FROM auth_sessions WHERE user_id = $1", a.OwnerUser).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	read(&before)
	for range 2 {
		st := c.openStream("")
		time.Sleep(300 * time.Millisecond)
		st.cancel()
		st.closedWithin(time.Second)
	}
	read(&after)
	if !after.Equal(before) {
		t.Fatalf("stream renovou a inatividade: %s → %s", before, after)
	}
}

// opportunity.changed (ADR 0015): proprietária (escopo de empresa) recebe todos; o vendedor só os das oportunidades
// dele; o colega não recebe os do outro; nada do responsável sai no evento.
func TestStreamOpportunityChangedRespectsOwnership(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar SSE Comercial")
	owner, seller, other := s.newClient(), s.newClient(), s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	seller.login(f.SellerEmail, sellerPassword)
	other.login(f.Seller2Email, sellerPassword)
	ownerStream, sellerStream, otherStream := owner.openStream(""), seller.openStream(""), other.openStream("")

	res, body := seller.do(http.MethodPost, "/api/v1/customers", map[string]any{"kind": "person", "display_name": "Cliente SSE"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("cliente: %d %s", res.StatusCode, body)
	}
	var cust struct{ Id string }
	mustJSON(t, body, &cust)
	res, body = seller.do(http.MethodPost, "/api/v1/opportunities", map[string]any{"customer_id": cust.Id, "title": "Lead SSE"})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("oportunidade: %d %s", res.StatusCode, body)
	}
	var opp struct{ Id string }
	mustJSON(t, body, &opp)

	for name, st := range map[string]*sseConn{"proprietária": ownerStream, "vendedor": sellerStream} {
		ev, ok := st.next(t, 3*time.Second)
		if !ok || ev.Type != "opportunity.changed" || ev.Data.AggregateID != opp.Id {
			t.Fatalf("%s deveria receber opportunity.changed de %s: %+v (recebido=%v)", name, opp.Id, ev, ok)
		}
		if strings.Contains(ev.Raw, f.SellerMember.String()) || strings.Contains(ev.Raw, "owner") {
			t.Fatalf("evento expôs o responsável: %s", ev.Raw)
		}
	}
	if ev, ok := otherStream.next(t, time.Second); ok {
		t.Fatalf("colega recebeu aviso de oportunidade alheia: %+v", ev)
	}
}
