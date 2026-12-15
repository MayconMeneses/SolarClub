package app_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"integradoras/api/internal/httpapi/apitypes"
)

// Aviso de resposta nova (ADR 0039): por conta de portal, só resposta da equipe, marca explícita que só avança e
// nunca passa da última mensagem, e nada de chamado alheio.
func TestPortalTicketUnreadReplies(t *testing.T) {
	pc := newPortalCase(t, "Solar Portal Lidas")
	ana := pc.customerClient(t)
	bia := pc.customerClient(t) // segunda conta do mesmo cliente
	tk := pc.openTicket(t, ana, "Inversor desligando")
	unread := func(c *client) apitypes.PortalTicket {
		t.Helper()
		items, body := portalTicketList(t, c)
		for _, x := range items {
			if x.Id == tk.Id {
				return x
			}
		}
		t.Fatalf("chamado fora da lista: %s", body)
		return apitypes.PortalTicket{}
	}
	readPath := "/api/v1/portal/tickets/" + tk.Id.String() + "/read"
	markRead := func(c *client, upTo time.Time) {
		t.Helper()
		res, body := c.do(http.MethodPost, readPath, map[string]any{"read_up_to": upTo})
		expectStatus(t, "marcar como lido", res, body, http.StatusNoContent)
	}
	staffSays := func(text string) {
		t.Helper()
		res, body := pc.owner.do(http.MethodPost, "/api/v1/projects/"+pc.prjA.Id.String()+"/tickets/"+tk.Id.String()+"/messages",
			map[string]any{"body": text})
		expectStatus(t, "resposta da equipe", res, body, http.StatusCreated)
	}

	if unread(ana).Unread {
		t.Fatal("chamado sem resposta não tem aviso")
	}
	// Mensagem do próprio cliente não vira aviso.
	res, body := bia.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/messages", map[string]any{"body": "Também notei."})
	expectStatus(t, "cliente escreve", res, body, http.StatusCreated)
	if unread(ana).Unread || unread(bia).Unread {
		t.Fatal("mensagem do cliente não é resposta nova")
	}

	staffSays("Vamos verificar amanhã.")
	first := unread(ana)
	if !first.Unread || !unread(bia).Unread {
		t.Fatal("resposta da equipe é nova para as duas contas")
	}
	shown := first.Messages[len(first.Messages)-1].CreatedAt

	// Ana marca até o que viu; a Bia continua com o aviso dela.
	markRead(ana, shown)
	if unread(ana).Unread || !unread(bia).Unread {
		t.Fatal("marcar como lido vale só para a conta que leu")
	}
	// Resposta depois da marca volta a ser nova.
	staffSays("Chegamos às 9h.")
	if !unread(ana).Unread {
		t.Fatal("resposta depois da marca é nova")
	}
	// Marca antiga não volta atrás nem apaga o aviso da nova; marca no futuro para na última mensagem.
	markRead(ana, shown.Add(-time.Hour))
	if !unread(ana).Unread {
		t.Fatal("marca antiga não pode esconder a resposta nova")
	}
	markRead(ana, time.Now().Add(24*time.Hour))
	if unread(ana).Unread {
		t.Fatal("marca até agora cobre a última resposta")
	}
	staffSays("Peça trocada.")
	if !unread(ana).Unread {
		t.Fatal("marca no futuro não pode esconder a resposta seguinte")
	}
	// Quem responde leu a conversa.
	res, body = ana.do(http.MethodPost, "/api/v1/portal/tickets/"+tk.Id.String()+"/messages", map[string]any{"body": "Obrigada!"})
	expectStatus(t, "cliente responde", res, body, http.StatusCreated)
	if unread(ana).Unread {
		t.Fatal("depois de responder, o aviso some")
	}

	// Outro cliente: 404, e nenhuma marca gravada para ele.
	_, token := pc.invite(t, pc.custB.Id)
	email := "portal-b-" + uuid.NewString()[:8] + "@exemplo.test"
	res, body = pc.redeem(token, email)
	expectStatus(t, "resgate B", res, body, http.StatusCreated)
	other := pc.s.newClient()
	other.login(email, portalPassword)
	res, body = other.do(http.MethodPost, readPath, map[string]any{"read_up_to": time.Now()})
	expectProblem(t, "outro cliente marca", res, body, http.StatusNotFound, "not_found")
	// Chamado inexistente e equipe: 404 e 403.
	res, body = ana.do(http.MethodPost, "/api/v1/portal/tickets/"+uuid.NewString()+"/read", map[string]any{"read_up_to": time.Now()})
	expectProblem(t, "chamado inexistente", res, body, http.StatusNotFound, "not_found")
	res, body = pc.owner.do(http.MethodPost, readPath, map[string]any{"read_up_to": time.Now()})
	expectStatus(t, "equipe na rota do portal", res, body, http.StatusForbidden)

	// No banco: uma marca por conta, nenhuma do cliente B; e a marca não volta atrás nem pelo SQL.
	if n := ownerQueryInt(t, pc.ten.ID, "SELECT count(*) FROM portal_ticket_reads WHERE ticket_id = $1", tk.Id); n != 2 {
		t.Fatalf("marcas gravadas: %d (esperava 2, uma por conta)", n)
	}
	requireAppSQLState(t, pc.ten, "marca voltando atrás", "23514",
		"UPDATE portal_ticket_reads SET read_up_to = read_up_to - interval '1 day' WHERE ticket_id = $1", tk.Id)
}
