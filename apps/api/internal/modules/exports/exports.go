// Package exports entrega a exportação de dados essenciais e da auditoria da empresa (docs/adr/0028).
//
// Download síncrono em ZIP, um CSV por conjunto, lido num único retrato do banco (REPEATABLE READ, somente
// leitura, sob RLS como a aplicação). Nada fica guardado em armazenamento nem no navegador. A auditoria é gravada e
// confirmada antes do envio, para não sumir se a pessoa interromper o download.
package exports

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authn"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
)

type Handlers struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
}

// Mount registra as rotas sob /api/v1, exigindo sessão.
func (h *Handlers) Mount(r chi.Router, requireSession func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(refuseCrossSite, requireSession)
		r.Get("/exports/data", h.export("tenant.data.export", "tenant.data.export", "dados", dataSets))
		r.Get("/exports/audit", h.export("tenant.audit.read", "tenant.audit.export", "auditoria", auditSets))
	})
}

// refuseCrossSite (revisão de segurança, ADR 0030, F6): a exportação é um GET com efeito, porque grava auditoria e
// gera um ZIP com dados pessoais. O cookie SameSite=Lax vai junto numa navegação vinda de outro site, então uma
// página de fora poderia disparar o download no navegador de quem está logado. A tela usa link da própria origem
// (same-origin); acesso direto pela barra de endereço (none) e navegador sem o cabeçalho continuam aceitos.
func refuseCrossSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := r.Header.Get("Sec-Fetch-Site"); s == "cross-site" || s == "same-site" {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "cross_site_request", "Exportação só pela própria aplicação")
			return
		}
		next.ServeHTTP(w, r)
	})
}

var errDenied = errors.New("exports: sem permissão")

func (h *Handlers) export(code, action, name string, sets []dataset) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := authn.PrincipalFrom(r.Context())
		if p == nil || p.TenantID == nil {
			httpserver.WriteProblem(w, r, http.StatusConflict, "tenant_not_selected", "Escolha uma empresa para continuar")
			return
		}
		ev := audit.Event{Action: action, ResourceType: "tenant", ResourceID: p.TenantID, ActorUserID: p.UserID,
			RequestID: httpserver.RequestID(r.Context())}
		// 1) Autoriza e grava a auditoria, confirmada antes de qualquer byte do arquivo.
		err := database.InTenantTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
			g, err := authorization.Load(ctx, q)
			if errors.Is(err, authorization.ErrNoActiveMembership) {
				return errDenied
			}
			if err != nil {
				return err
			}
			if !g.Allows(code, authorization.ScopeTenant) {
				return errDenied
			}
			ev.Outcome = "success"
			return audit.Record(ctx, q, ev)
		})
		if errors.Is(err, errDenied) {
			if aerr := audit.RecordDenied(r.Context(), h.Pool, *p.TenantID, ev); aerr != nil {
				h.Log.ErrorContext(r.Context(), "auditar negação", "request_id", ev.RequestID, "err", aerr)
			}
			httpserver.Forbidden(w, r)
			return
		}
		if err != nil {
			h.Log.ErrorContext(r.Context(), "autorizar exportação", "request_id", ev.RequestID, "err", err)
			httpserver.Internal(w, r)
			return
		}

		// 2) Envia. Depois do primeiro byte não há como mudar o status: em erro, o ZIP fica sem o fechamento e o
		// arquivo chega inválido (o navegador ou o programa de descompactar acusa), e o erro vai para o log.
		started := false
		err = database.InTenantSnapshotTx(r.Context(), h.Pool, *p.TenantID, p.UserID, func(ctx context.Context, _ *dbgen.Queries, tx pgx.Tx) error {
			hd := w.Header()
			hd.Set("Content-Type", "application/zip")
			// Cache-Control: no-store já vem do middleware de segurança (httpserver.SecurityHeaders).
			hd.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="exportacao-%s-%s.zip"`, name, time.Now().UTC().Format("20060102")))
			w.WriteHeader(http.StatusOK)
			started = true
			zw := zip.NewWriter(w)
			for _, d := range sets {
				if err := writeCSV(ctx, tx, zw, d); err != nil {
					return fmt.Errorf("%s: %w", d.file, err)
				}
			}
			return zw.Close()
		})
		if err != nil {
			h.Log.ErrorContext(r.Context(), "exportar", "request_id", ev.RequestID, "err", err)
			if !started {
				httpserver.Internal(w, r)
			}
		}
	}
}

// bom faz o Excel abrir o CSV como UTF-8.
var bom = []byte{0xEF, 0xBB, 0xBF}

func writeCSV(ctx context.Context, tx pgx.Tx, zw *zip.Writer, d dataset) error {
	f, err := zw.CreateHeader(&zip.FileHeader{Name: d.file, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return err
	}
	if _, err := f.Write(bom); err != nil {
		return err
	}
	// Formato texto do PostgreSQL: cada valor chega como o banco o escreve (datas, números, uuid, json).
	rows, err := tx.Query(ctx, d.sql, pgx.QueryResultFormats{pgx.TextFormatCode})
	if err != nil {
		return err
	}
	defer rows.Close()
	cw := csv.NewWriter(f)
	fields := rows.FieldDescriptions()
	header := make([]string, len(fields))
	for i, fd := range fields {
		header[i] = fd.Name
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	rec := make([]string, len(fields))
	for rows.Next() {
		for i, raw := range rows.RawValues() {
			rec[i] = neutralize(string(raw))
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}
