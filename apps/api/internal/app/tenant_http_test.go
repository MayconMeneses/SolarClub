package app_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/app"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/database"
)

// Usuário com duas empresas escolhe uma; empresa alheia responde 404; a troca gira cookie e CSRF.
func TestSelectTenantRotatesSession(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	a := newTenant(t, "Solar Seleção A")
	b := newTenant(t, "Solar Seleção B")
	other := newTenant(t, "Solar Seleção Alheia")
	// O owner de A também vira membro (vendedor) de B.
	err := database.InTenantTx(context.Background(), env.AppPool, b.ID, b.OwnerUser, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		mid := uuid.Must(uuid.NewV7())
		if _, err := q.CreateMembership(ctx, dbgen.CreateMembershipParams{ID: mid, UserID: a.OwnerUser, Status: "active", InvitedByUserID: &b.OwnerUser}); err != nil {
			return err
		}
		seller, err := q.GetSystemRoleByKey(ctx, "seller")
		if err != nil {
			return err
		}
		_, err = q.AssignRole(ctx, dbgen.AssignRoleParams{ID: uuid.Must(uuid.NewV7()), MembershipID: mid, RoleID: seller.ID, ScopeType: "tenant"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	c := s.newClient()
	info := c.login(a.OwnerEmail, ownerPassword)
	if info.ActiveTenant != nil {
		t.Fatalf("com duas empresas nenhuma deveria ficar ativa sozinha: %+v", info.ActiveTenant)
	}
	if res, body := c.do(http.MethodGet, "/api/v1/members", nil); res.StatusCode != http.StatusConflict || problemType(t, body) != "/problems/tenant_not_selected" {
		t.Fatalf("sem empresa ativa: esperava 409 tenant_not_selected, veio %d %s", res.StatusCode, body)
	}
	res, body := c.do(http.MethodGet, "/api/v1/tenants", nil)
	var list struct{ Items []apitypes.TenantSummary }
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 2 {
		t.Fatalf("GET /tenants: %d, %d itens", res.StatusCode, len(list.Items))
	}

	if res, _ := c.do(http.MethodPost, "/api/v1/tenants/"+other.ID.String()+"/select", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("selecionar empresa alheia: esperava 404, veio %d", res.StatusCode)
	}
	if res, _ := c.do(http.MethodPost, "/api/v1/tenants/nao-e-uuid/select", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("id inválido: esperava 400, veio %d", res.StatusCode)
	}

	oldCookie, oldCSRF := c.sessionCookie().Value, c.csrf
	res, body = c.do(http.MethodPost, "/api/v1/tenants/"+b.ID.String()+"/select", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("selecionar B: %d %s", res.StatusCode, body)
	}
	mustJSON(t, body, &info)
	if info.ActiveTenant == nil || info.ActiveTenant.Id != b.ID || info.CsrfToken == oldCSRF || c.sessionCookie().Value == oldCookie {
		t.Fatalf("troca de empresa deveria girar cookie e CSRF e ativar B: %+v", info.ActiveTenant)
	}
	if hasPermission(info, "tenant.member.read", "tenant") {
		t.Fatal("em B o usuário é vendedor; não pode ler membros")
	}
	c.csrf = info.CsrfToken

	var cur apitypes.Tenant
	res, body = c.do(http.MethodGet, "/api/v1/tenants/current", nil)
	mustJSON(t, body, &cur)
	if res.StatusCode != http.StatusOK || cur.Id != b.ID {
		t.Fatalf("empresa atual: %d %+v", res.StatusCode, cur)
	}
	stale := s.newClient()
	stale.http.Jar.SetCookies(mustURL(s.origin), []*http.Cookie{{Name: "__Host-session", Value: oldCookie, Path: "/", Secure: true}})
	if res, _ := stale.do(http.MethodGet, "/api/v1/auth/session", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cookie anterior à troca deveria ter morrido: %d", res.StatusCode)
	}
}

func TestMembersRequirePermissionAndAuditDenial(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Membros")
	seller := s.newClient()
	seller.login(f.SellerEmail, sellerPassword)
	before := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action = 'tenant.member.list' AND outcome = 'denied'")
	res, body := seller.do(http.MethodGet, "/api/v1/members", nil)
	if res.StatusCode != http.StatusForbidden || problemType(t, body) != "/problems/forbidden" {
		t.Fatalf("vendedor listando membros: esperava 403, veio %d %s", res.StatusCode, body)
	}
	after := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action = 'tenant.member.list' AND outcome = 'denied'")
	if after != before+1 {
		t.Fatalf("negação não auditada (antes %d, depois %d)", before, after)
	}
	if res, _ := seller.do(http.MethodPost, "/api/v1/members/"+f.AdminMember.String()+"/revoke", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("vendedor revogando membro: esperava 403, veio %d", res.StatusCode)
	}

	owner := s.newClient()
	owner.login(f.OwnerEmail, ownerPassword)
	seen := map[uuid.UUID]bool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		path := "/api/v1/members?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		res, body := owner.do(http.MethodGet, path, nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("página %d: %d %s", page, res.StatusCode, body)
		}
		var p apitypes.MemberPage
		mustJSON(t, body, &p)
		for _, m := range p.Items {
			if seen[m.MembershipId] {
				t.Fatalf("membro repetido entre páginas")
			}
			seen[m.MembershipId] = true
		}
		if p.NextCursor == nil {
			break
		}
		cursor = p.NextCursor.String()
	}
	if len(seen) != 6 { // owner, admin, dois vendedores, engenharia e financeiro (fixture)
		t.Fatalf("paginação deveria trazer os 6 membros, trouxe %d", len(seen))
	}
	if res, _ := owner.do(http.MethodGet, "/api/v1/members?limit=1000", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("limit acima do máximo: esperava 400, veio %d", res.StatusCode)
	}
}

func TestRevokeMemberEndsTheirTenantAccess(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Revogação")
	other := newTenant(t, "Solar Revogação Outra")
	seller := s.newClient()
	seller.login(f.SellerEmail, sellerPassword)
	if res, _ := seller.do(http.MethodGet, "/api/v1/tenants/current", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("antes da revogação o vendedor acessa a empresa: %d", res.StatusCode)
	}

	admin := s.newClient()
	admin.login(f.AdminEmail, adminPassword)
	if res, body := admin.do(http.MethodPost, "/api/v1/members/"+f.OwnerMember.String()+"/revoke", nil); res.StatusCode != http.StatusConflict || problemType(t, body) != "/problems/cannot_revoke_owner" {
		t.Fatalf("admin revogando owner: esperava 409, veio %d %s", res.StatusCode, body)
	}
	if res, body := admin.do(http.MethodPost, "/api/v1/members/"+f.AdminMember.String()+"/revoke", nil); res.StatusCode != http.StatusConflict || problemType(t, body) != "/problems/cannot_revoke_self" {
		t.Fatalf("admin revogando a si mesmo: esperava 409, veio %d %s", res.StatusCode, body)
	}
	if res, _ := admin.do(http.MethodPost, "/api/v1/members/"+other.SellerMember.String()+"/revoke", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("membro de outra empresa: esperava 404, veio %d", res.StatusCode)
	}
	if res, body := admin.do(http.MethodPost, "/api/v1/members/"+f.SellerMember.String()+"/revoke", nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revogar vendedor: %d %s", res.StatusCode, body)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM role_assignments WHERE membership_id = $1 AND revoked_at IS NULL", f.SellerMember); n != 0 {
		t.Fatalf("atribuições de papel do revogado continuam ativas: %d", n)
	}
	if n := ownerQueryInt(t, f.ID, "SELECT count(*) FROM audit_events WHERE action = 'tenant.member.revoke' AND outcome = 'success' AND resource_id = $1", f.SellerMember); n != 1 {
		t.Fatalf("revogação não auditada: %d", n)
	}

	// A sessão do vendedor continua existindo, mas sem a empresa.
	if res, body := seller.do(http.MethodGet, "/api/v1/tenants/current", nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("depois da revogação: esperava 409 sem empresa, veio %d %s", res.StatusCode, body)
	}
	res, body := seller.do(http.MethodGet, "/api/v1/tenants", nil)
	var list struct{ Items []apitypes.TenantSummary }
	mustJSON(t, body, &list)
	if res.StatusCode != http.StatusOK || len(list.Items) != 0 {
		t.Fatalf("revogado ainda lista a empresa: %d itens", len(list.Items))
	}
	if res, _ := seller.do(http.MethodPost, "/api/v1/tenants/"+f.ID.String()+"/select", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("revogado reselecionando a empresa: esperava 404, veio %d", res.StatusCode)
	}
}

// Papel atribuído só a um projeto não concede alcance de empresa (escopo efetivo = o mais restrito).
func TestProjectScopedAssignmentDoesNotGrantTenantScope(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Escopo")
	// O vendedor ganha "administrator", mas só num projeto.
	err := database.InTenantTx(context.Background(), env.AppPool, f.ID, f.OwnerUser, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		admin, err := q.GetSystemRoleByKey(ctx, "administrator")
		if err != nil {
			return err
		}
		project := uuid.Must(uuid.NewV7())
		_, err = q.AssignRole(ctx, dbgen.AssignRoleParams{ID: uuid.Must(uuid.NewV7()), MembershipID: f.SellerMember, RoleID: admin.ID,
			ScopeType: "project", ScopeID: &project, GrantedByUserID: &f.OwnerUser})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	c := s.newClient()
	info := c.login(f.SellerEmail, sellerPassword)
	if hasPermission(info, "tenant.member.manage", "tenant") || !hasPermission(info, "tenant.member.manage", "project") {
		t.Fatalf("permissão deveria aparecer só com escopo de projeto: %+v", info.Permissions)
	}
	if res, _ := c.do(http.MethodGet, "/api/v1/members", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("admin de um só projeto listando membros da empresa: esperava 403, veio %d", res.StatusCode)
	}
}

// Mudança de papel vale na próxima requisição da mesma sessão (permissões são avaliadas a cada requisição).
func TestRoleChangeTakesEffectOnExistingSession(t *testing.T) {
	s := newServer(t, app.DefaultLimits())
	f := newTenant(t, "Solar Troca de Papel")
	c := s.newClient()
	c.login(f.AdminEmail, adminPassword)
	if res, _ := c.do(http.MethodGet, "/api/v1/members", nil); res.StatusCode != http.StatusOK {
		t.Fatalf("admin antes da troca: %d", res.StatusCode)
	}
	err := database.InTenantTx(context.Background(), env.AppPool, f.ID, f.OwnerUser, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		if _, err := q.RevokeRoleAssignments(ctx, f.AdminMember); err != nil {
			return err
		}
		seller, err := q.GetSystemRoleByKey(ctx, "seller")
		if err != nil {
			return err
		}
		_, err = q.AssignRole(ctx, dbgen.AssignRoleParams{ID: uuid.Must(uuid.NewV7()), MembershipID: f.AdminMember, RoleID: seller.ID, ScopeType: "tenant"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := c.do(http.MethodGet, "/api/v1/members", nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("mesma sessão depois de virar vendedor: esperava 403, veio %d", res.StatusCode)
	}
}
