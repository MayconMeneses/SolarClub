package app_test

import (
	"context"
	"testing"

	"integradoras/api/internal/app"
	"integradoras/api/internal/modules/commercial"
)

// §13.4: job com a empresa errada no argumento não alcança documento de outra empresa. O worker usa o papel da
// aplicação, então a RLS decide: para a empresa B, o documento de A não existe.
func TestVerifyJobWithForgedTenantTouchesNothing(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a, b := newTenant(t, "Solar Job A"), newTenant(t, "Solar Job B")
	seller, opp := salesFlow(t, s, a)
	f := docFlow{t: t, s: s, c: seller, opp: opp}
	doc := f.sendAndComplete(pdfSintetico("job forjado"), "application/pdf")

	status := func() int {
		return ownerQueryInt(t, a.ID, "SELECT count(*) FROM documents WHERE id = $1 AND status = 'quarantined'", doc.Id)
	}
	audits := func(tenant tenantFixture) int {
		return ownerQueryInt(t, tenant.ID, "SELECT count(*) FROM audit_events WHERE resource_id = $1 AND action IN ('document.file.verify', 'document.file.reject')", doc.Id)
	}
	if status() != 1 {
		t.Fatal("o documento deveria começar em quarentena")
	}
	forged := commercial.VerifyDocumentArgs{TenantID: b.ID, DocumentID: doc.Id, ActorUserID: b.OwnerUser}
	if err := commercial.VerifyDocument(context.Background(), env.AppPool, s.docs, forged); err != nil {
		t.Fatalf("job forjado deveria ser ignorado sem erro: %v", err)
	}
	// Usuário de A com a empresa B no argumento: mesma coisa.
	forged.ActorUserID = a.SellerUser
	if err := commercial.VerifyDocument(context.Background(), env.AppPool, s.docs, forged); err != nil {
		t.Fatalf("job forjado deveria ser ignorado sem erro: %v", err)
	}
	if status() != 1 || audits(a) != 0 || audits(b) != 0 {
		t.Fatalf("job forjado alterou algo: quarentena=%d auditoria A=%d B=%d", status(), audits(a), audits(b))
	}
	// Controle: o job legítimo verifica. Sem isto, o teste passaria até com a verificação quebrada.
	f.verify(doc, commercial.VerifyDocumentArgs{TenantID: a.ID, ActorUserID: a.SellerUser})
	if status() != 0 || audits(a) != 1 {
		t.Fatalf("job legítimo não verificou: quarentena=%d auditoria=%d", status(), audits(a))
	}
}
