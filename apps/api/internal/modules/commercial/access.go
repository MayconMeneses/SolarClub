// Package commercial expõe o caminho comercial provisório da Fase 4 (docs/adr/0011): clientes, contatos,
// oportunidades, atividades, propostas e o aceite que cria o projeto. Contrato em contracts/openapi/v1.
package commercial

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/jobs"
	"integradoras/api/internal/platform/storage"
)

// Handlers concentra as dependências explícitas do módulo; não há estado global.
type Handlers struct {
	Pool    *pgxpool.Pool
	Log     *slog.Logger
	Storage storage.Runtime // documentos (ADR 0013); Enabled=false → rotas de documento respondem 503
	Jobs    *jobs.Client    // insere o job de verificação na mesma transação
	// Portal do cliente (ADR 0031): hash de senha no resgate do convite e limite de resgates por IP.
	Hasher     *authn.Hasher
	RedeemByIP *authn.Limiter
	// Tentativas por convite: um só link não serve para testar e-mails cadastrados na plataforma (ADR 0038).
	RedeemByInvite *authn.Limiter
	// Chamados do portal (ADR 0032): limite de envios por conta de cliente.
	PortalWrites *authn.Limiter
}

var (
	errDenied   = errors.New("commercial: permissão negada")
	errNotFound = errors.New("commercial: não encontrado ou fora do alcance")
)

// conflictError vira 409 com o código dado (version_conflict, opportunity_closed...).
type conflictError struct{ code, title string }

func (e conflictError) Error() string { return "commercial: conflito " + e.code }

// invalidError vira 422 com o campo e o motivo.
type invalidError struct{ field, code string }

func (e invalidError) Error() string { return "commercial: inválido " + e.field }

// access é o resultado da autorização: o escopo efetivo decide o filtro de posse (ADR 0011 H6).
type access struct {
	membership uuid.UUID
	scope      authorization.Scope
}

// owner devolve nil para escopo de empresa e o próprio membership para escopo "self".
func (a access) owner() *uuid.UUID {
	if a.scope >= authorization.ScopeTenant {
		return nil
	}
	id := a.membership
	return &id
}

func (a access) tenantWide() bool { return a.scope >= authorization.ScopeTenant }

// authorize nega por padrão. Só escopos "tenant" e "self" dão acesso aqui: "project" e "shared_resource"
// dependem de vínculo com projeto, que ainda não existe (H6).
func authorize(ctx context.Context, q *dbgen.Queries, code string) (access, error) {
	g, err := authorization.Load(ctx, q)
	if errors.Is(err, authorization.ErrNoActiveMembership) {
		return access{}, errDenied
	}
	if err != nil {
		return access{}, err
	}
	s := g.ScopeOf(code)
	if s != authorization.ScopeTenant && s != authorization.ScopeSelf {
		return access{}, errDenied
	}
	return access{membership: g.MembershipID, scope: s}, nil
}

func requireTenant(w http.ResponseWriter, r *http.Request) (*authn.Principal, bool) {
	p, _ := authn.PrincipalFrom(r.Context())
	if p == nil || p.TenantID == nil {
		httpserver.WriteProblem(w, r, http.StatusConflict, "tenant_not_selected", "Escolha uma empresa para continuar")
		return nil, false
	}
	return p, true
}

// respond traduz o erro da transação na resposta; ok é chamado só quando não houve erro.
func (h *Handlers) respond(w http.ResponseWriter, r *http.Request, p *authn.Principal, ev audit.Event, err error, ok func()) {
	var conflict conflictError
	var invalid invalidError
	switch {
	case err == nil:
		ok()
	case errors.Is(err, errDenied):
		ev.ActorUserID, ev.RequestID = p.UserID, httpserver.RequestID(r.Context())
		if aerr := audit.RecordDenied(r.Context(), h.Pool, *p.TenantID, ev); aerr != nil {
			h.Log.ErrorContext(r.Context(), "auditar negação", "request_id", ev.RequestID, "err", aerr)
		}
		httpserver.Forbidden(w, r)
	case errors.Is(err, errNotFound):
		httpserver.NotFound(w, r)
	case errors.As(err, &conflict):
		httpserver.WriteProblem(w, r, http.StatusConflict, conflict.code, conflict.title)
	case errors.As(err, &invalid):
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", "Dados inválidos",
			httpserver.FieldError{Field: invalid.field, Code: invalid.code})
	default:
		h.Log.ErrorContext(r.Context(), ev.Action, "request_id", httpserver.RequestID(r.Context()), "err", err)
		httpserver.Internal(w, r)
	}
}

// success grava a auditoria da alteração dentro da transação de negócio.
func success(ctx context.Context, q *dbgen.Queries, p *authn.Principal, ev audit.Event) error {
	ev.ActorUserID, ev.Outcome, ev.RequestID = p.UserID, "success", httpserver.RequestID(ctx)
	return audit.Record(ctx, q, ev)
}

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Identificador inválido",
			httpserver.FieldError{Field: name, Code: "invalid_uuid"})
		return uuid.Nil, false
	}
	return id, true
}

const (
	defaultPageSize = 50
	maxPageSize     = 100
)

// page lê limit e cursor (ID depois do qual continuar).
func page(w http.ResponseWriter, r *http.Request) (int, *uuid.UUID, bool) {
	limit := defaultPageSize
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageSize {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
				httpserver.FieldError{Field: "limit", Code: "out_of_range"})
			return 0, nil, false
		}
		limit = n
	}
	after, ok := queryUUID(w, r, "cursor")
	return limit, after, ok
}

// searchParam lê o texto da busca das listas (ADR 0047); vazio ou só espaços equivale a não buscar.
func searchParam(w http.ResponseWriter, r *http.Request) (*string, bool) {
	v := strings.TrimSpace(r.URL.Query().Get("search"))
	if v == "" {
		return nil, true
	}
	if !utf8.ValidString(v) || strings.ContainsRune(v, 0) || utf8.RuneCountInString(v) > 100 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
			httpserver.FieldError{Field: "search", Code: "invalid"})
		return nil, false
	}
	return &v, true
}

func queryUUID(w http.ResponseWriter, r *http.Request, name string) (*uuid.UUID, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, true
	}
	id, err := uuid.Parse(v)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_parameter", "Parâmetro inválido",
			httpserver.FieldError{Field: name, Code: "invalid_uuid"})
		return nil, false
	}
	return &id, true
}

// decodeFull lê o corpo de forma estrita e exige que todas as chaves listadas estejam presentes (mesmo com
// null): em PATCH de estado completo, chave ausente não pode virar "apagar o campo" sem querer (H13).
func decodeFull(w http.ResponseWriter, r *http.Request, dst any, keys ...string) bool {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Corpo da requisição grande demais")
			return false
		}
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if !httpserver.DecodeJSON(w, r, dst) {
		return false
	}
	var present map[string]json.RawMessage
	_ = json.Unmarshal(raw, &present) // já validado como objeto acima
	for _, k := range keys {
		if _, ok := present[k]; !ok {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido",
				httpserver.FieldError{Field: k, Code: "required"})
			return false
		}
	}
	return true
}

func mustV7() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		panic(err) // só falha se o gerador do SO falhar
	}
	return id
}
