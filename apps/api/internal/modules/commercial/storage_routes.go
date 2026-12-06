package commercial

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/authorization"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/httpserver"
	"integradoras/api/internal/platform/storage"
)

// Rotas que fazem o papel do bucket no armazenamento local (ADR 0013). Não usam sessão: o link assinado é a
// credencial, como numa URL pré-assinada. Mesmo assim a permissão da pessoa que pediu o link é conferida de novo
// (acesso revogado depois do pedido não envia nem baixa). Montadas fora do limite de corpo e do prazo das rotas
// comuns: o limite é o tamanho declarado na intenção.

// MountStorage registra as rotas de envio e download.
func (h *Handlers) MountStorage(r chi.Router) {
	r.Put("/storage/uploads/{token}", h.uploadDocumentContent)
	r.Get("/storage/downloads/{token}", h.downloadDocumentContent)
}

var errBadLink = errors.New("commercial: link inválido")

func (h *Handlers) linkClaims(w http.ResponseWriter, r *http.Request, purpose storage.Purpose) (storage.Claims, bool) {
	if h.documentsOff(w, r) {
		return storage.Claims{}, false
	}
	c, err := h.Storage.Signer.Verify(chi.URLParam(r, "token"), purpose, time.Now())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "invalid_link", "Link inválido ou vencido. Peça um novo.")
		return c, false
	}
	return c, true
}

func (h *Handlers) uploadDocumentContent(w http.ResponseWriter, r *http.Request) {
	c, ok := h.linkClaims(w, r, storage.PurposeUpload)
	if !ok {
		return
	}
	var status int
	var code, title string
	err := database.InTenantTx(r.Context(), h.Pool, c.TenantID, c.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "document.file.upload")
		if errors.Is(err, errDenied) || errors.Is(err, authorization.ErrNoActiveMembership) {
			return errBadLink
		}
		if err != nil {
			return err
		}
		if _, err := reachDocumentIn(ctx, q, uploadReachFor(a), c.DocumentID); err != nil {
			return errBadLink
		}
		d, err := q.DocLock(ctx, c.DocumentID)
		if err != nil {
			return err
		}
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		switch {
		case d.Status != "pending":
			status, code, title = http.StatusConflict, "already_uploaded", "Este arquivo já foi enviado"
			return nil
		case time.Now().After(d.UploadExpiresAt):
			return errBadLink
		case mt != d.ContentType:
			status, code, title = http.StatusUnsupportedMediaType, "content_type_mismatch", "Tipo do arquivo diferente do informado"
			return nil
		}
		n, sum, err := h.Storage.Store.Put(ctx, d.StorageKey, r.Body, d.DeclaredSize)
		switch {
		case errors.Is(err, storage.ErrTooLarge):
			status, code, title = http.StatusRequestEntityTooLarge, "payload_too_large", "Arquivo maior que o informado"
			return nil
		case errors.Is(err, storage.ErrExists):
			status, code, title = http.StatusConflict, "already_uploaded", "Este arquivo já foi enviado"
			return nil
		case err != nil:
			return err
		case n != d.DeclaredSize:
			if derr := h.Storage.Store.Delete(ctx, d.StorageKey); derr != nil {
				return derr
			}
			status, code, title = http.StatusUnprocessableEntity, "size_mismatch", "Tamanho do arquivo diferente do informado"
			return nil
		}
		if err := q.DocMarkUploaded(ctx, dbgen.DocMarkUploadedParams{Size: &n, Sha256: sum[:], ID: c.DocumentID}); err != nil {
			_ = h.Storage.Store.Delete(ctx, d.StorageKey) // a transação vai ser desfeita: não deixa objeto órfão
			return err
		}
		return audit.Record(ctx, q, audit.Event{ActorUserID: c.UserID, Action: "document.file.upload", ResourceType: "document",
			ResourceID: &c.DocumentID, Outcome: "success", RequestID: httpserver.RequestID(ctx)})
	})
	switch {
	case errors.Is(err, errBadLink):
		httpserver.WriteProblem(w, r, http.StatusForbidden, "invalid_link", "Link inválido ou vencido. Peça um novo.")
	case err != nil:
		h.Log.ErrorContext(r.Context(), "receber documento", "request_id", httpserver.RequestID(r.Context()), "err", err)
		httpserver.Internal(w, r)
	case status != 0:
		httpserver.WriteProblem(w, r, status, code, title)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handlers) downloadDocumentContent(w http.ResponseWriter, r *http.Request) {
	c, ok := h.linkClaims(w, r, storage.PurposeDownload)
	if !ok {
		return
	}
	var d dbgen.DocGetRow
	var body io.ReadCloser
	err := database.InTenantTx(r.Context(), h.Pool, c.TenantID, c.UserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		a, err := authorizeProject(ctx, q, "document.file.download")
		if errors.Is(err, errDenied) || errors.Is(err, authorization.ErrNoActiveMembership) {
			return errBadLink
		}
		if err != nil {
			return err
		}
		if d, err = reachDocumentIn(ctx, q, docReachFor(a), c.DocumentID); err != nil || d.Status != "verified" {
			return errBadLink
		}
		body, err = h.Storage.Store.Open(ctx, d.StorageKey)
		return err
	})
	if errors.Is(err, errBadLink) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "invalid_link", "Link inválido ou vencido. Peça um novo.")
		return
	}
	if err != nil {
		h.Log.ErrorContext(r.Context(), "baixar documento", "request_id", httpserver.RequestID(r.Context()), "err", err)
		httpserver.Internal(w, r)
		return
	}
	defer body.Close()
	hd := w.Header()
	hd.Set("Content-Type", d.ContentType) // sempre o tipo da lista permitida, nunca adivinhado
	// Nome em ASCII para navegadores que ignoram filename* (Safari) e o nome real em UTF-8 (RFC 5987).
	name := downloadName(d.OriginalName, d.ContentType)
	hd.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Content-Type-Options", "nosniff")
	if d.Size != nil {
		hd.Set("Content-Length", strconv.FormatInt(*d.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, body)
}

// asciiName troca o que não for letra, número, ponto, hífen, sublinhado ou espaço ASCII por "_" (sem aspas,
// barras ou quebras de linha no cabeçalho).
var typeExtensions = map[string][]string{"application/pdf": {".pdf"}, "image/jpeg": {".jpg", ".jpeg"}, "image/png": {".png"}}

// downloadName garante que o arquivo salvo termine na extensão do tipo verificado (revisão de segurança, ADR 0030):
// "fatura.pdf.exe" vira "fatura.pdf.exe.pdf" e o sistema operacional abre como PDF, nunca como programa.
func downloadName(name, contentType string) string {
	exts := typeExtensions[contentType]
	lower := strings.ToLower(name)
	for _, e := range exts {
		if strings.HasSuffix(lower, e) {
			return name
		}
	}
	if len(exts) == 0 {
		return name
	}
	return name + exts[0]
}

func asciiName(name string) string {
	out := []rune(name)
	for i, r := range out {
		if !(r < 128 && (r == '.' || r == '-' || r == '_' || r == ' ' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'))) {
			out[i] = '_'
		}
	}
	return string(out)
}
