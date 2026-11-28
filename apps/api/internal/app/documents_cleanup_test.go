package app_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/modules/commercial"
	"integradoras/api/internal/platform/storage"
)

// ageDocument envelhece as datas de um documento para simular abandono. Só no teste: como dono da tabela, com o
// gatilho de estados desligado dentro desta transação (o gatilho não deixa mudar datas sem mudar o estado).
func ageDocument(t *testing.T, tenant, doc uuid.UUID, set string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		for _, sql := range []string{"SELECT set_config('app.tenant_id', '" + tenant.String() + "', true)",
			"ALTER TABLE documents DISABLE TRIGGER documents_guard",
			"UPDATE documents SET " + set + " WHERE id = '" + doc.String() + "'",
			"ALTER TABLE documents ENABLE TRIGGER documents_guard"} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func docStatus(t *testing.T, tenant, doc uuid.UUID) string {
	t.Helper()
	switch ownerQueryInt(t, tenant, "SELECT CASE status WHEN 'pending' THEN 1 WHEN 'uploaded' THEN 2 WHEN 'expired' THEN 3 WHEN 'rejected' THEN 4 WHEN 'verified' THEN 5 ELSE 0 END FROM documents WHERE id = $1", doc) {
	case 1:
		return "pending"
	case 2:
		return "uploaded"
	case 3:
		return "expired"
	case 4:
		return "rejected"
	case 5:
		return "verified"
	}
	return "?"
}

// Limpeza de abandonados (ADR 0013, migration 00017): intenção vencida vira expired; envio parado há mais de 1 dia
// vira rejected (not_completed) com o arquivo apagado e o registro no histórico; o resto não muda. Vale para
// todas as empresas, uma de cada vez.
func TestCleanupAbandonedDocuments(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar Limpeza A")
	b := newTenant(t, "Solar Limpeza B")
	ca, oppA := salesFlow(t, s, a)
	cb, oppB := salesFlow(t, s, b)
	data := pdfSintetico("abandonado")
	fa := docFlow{t: t, s: s, c: ca, opp: oppA}
	fb := docFlow{t: t, s: s, c: cb, opp: oppB}

	res, pending, body := fa.intent("p.pdf", "application/pdf", len(data))
	expectStatus(t, "intenção que vai vencer", res, body, http.StatusCreated)
	uploaded := func(f docFlow) apitypes.Document {
		res, in, body := f.intent("u.pdf", "application/pdf", len(data))
		expectStatus(t, "intenção", res, body, http.StatusCreated)
		res, body = s.newClient().rawPut(in.UploadUrl, "application/pdf", data)
		expectStatus(t, "envio sem concluir", res, body, http.StatusNoContent)
		return in.Document
	}
	staleA, staleB, fresh := uploaded(fa), uploaded(fb), uploaded(fa)
	verified := fa.sendAndComplete(data, "application/pdf")
	fa.verify(verified, commercial.VerifyDocumentArgs{TenantID: a.ID, ActorUserID: a.SellerUser})

	ageDocument(t, a.ID, pending.Document.Id, "upload_expires_at = now() - interval '2 hours'")
	ageDocument(t, a.ID, staleA.Id, "uploaded_at = now() - interval '2 days'")
	ageDocument(t, b.ID, staleB.Id, "uploaded_at = now() - interval '2 days'")

	if _, err := commercial.CleanupDocuments(context.Background(), env.AppPool, s.docs, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tenant, doc uuid.UUID
		want        string
	}{{a.ID, pending.Document.Id, "expired"}, {a.ID, staleA.Id, "rejected"}, {b.ID, staleB.Id, "rejected"},
		{a.ID, fresh.Id, "uploaded"}, {a.ID, verified.Id, "verified"}} {
		if got := docStatus(t, c.tenant, c.doc); got != c.want {
			t.Fatalf("documento %s: %s, esperava %s", c.doc, got, c.want)
		}
	}
	if f, err := s.docs.Store.Open(context.Background(), storage.Key(a.ID, staleA.Id)); err == nil {
		f.Close()
		t.Fatal("arquivo do envio abandonado não foi apagado")
	}
	f, err := s.docs.Store.Open(context.Background(), storage.Key(a.ID, fresh.Id))
	if err != nil {
		t.Fatalf("arquivo recente apagado: %v", err)
	}
	f.Close()
	if n := ownerQueryInt(t, a.ID, "SELECT count(*) FROM opportunity_events WHERE kind = 'document_rejected' AND to_value = 'not_completed' AND ref_id = $1", staleA.Id); n != 1 {
		t.Fatalf("histórico do abandono: %d", n)
	}
	// Concluir depois da limpeza não ressuscita o documento.
	sum := sha256.Sum256(data)
	res, body = ca.do(http.MethodPost, "/api/v1/documents/"+staleA.Id.String()+"/complete", map[string]any{"sha256": hex.EncodeToString(sum[:])})
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"rejected"`) {
		t.Fatalf("concluir abandonado: %d %s", res.StatusCode, body)
	}
	// Repetir é seguro e não muda nada.
	if _, err := commercial.CleanupDocuments(context.Background(), env.AppPool, s.docs, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := docStatus(t, a.ID, fresh.Id); got != "uploaded" {
		t.Fatalf("segunda execução mexeu no recente: %s", got)
	}
}

// O chamador não amplia o efeito: cortes recentes demais são recusados pelo banco.
func TestCleanupRefusesShortCutoffs(t *testing.T) {
	newServer(t, app.DefaultLimits())
	err := pgx.BeginFunc(context.Background(), mustAppConn(t), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "SELECT * FROM documents_expire_stale(now(), now() - interval '2 days')")
		return err
	})
	if err == nil {
		t.Fatal("corte de intenção no presente aceito")
	}
}

func mustAppConn(t *testing.T) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), env.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}
