package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

// Problem segue RFC 9457 (Problem Details). Nunca carrega SQL, stack trace ou segredo.
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
}

// FieldError aponta o campo inválido sem ecoar o valor recebido.
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// WriteProblem responde com application/problem+json. code vira o "type" (/problems/<code>).
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, title string, fields ...FieldError) {
	p := Problem{Type: "/problems/" + code, Title: title, Status: status, RequestID: RequestID(r.Context()), Errors: fields}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// WriteJSON responde 2xx com JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Erros comuns, para os handlers não reinventarem títulos.
func Unauthorized(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Sessão ausente ou expirada")
}
func Forbidden(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusForbidden, "forbidden", "Sem permissão para esta ação")
}
func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusNotFound, "not_found", "Recurso não encontrado")
}
func Internal(w http.ResponseWriter, r *http.Request) {
	WriteProblem(w, r, http.StatusInternalServerError, "internal", "Erro interno")
}

// DecodeJSON lê um corpo JSON estrito: tipo de conteúdo correto, campos desconhecidos recusados,
// um único objeto e tamanho limitado pelo middleware. Em erro já responde e devolve false.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		WriteProblem(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "Use Content-Type: application/json")
		return false
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteProblem(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Corpo da requisição grande demais")
			return false
		}
		field := ""
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			field = strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido", FieldError{Field: field, Code: "unknown_field"})
			return false
		}
		WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo inválido")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		WriteProblem(w, r, http.StatusBadRequest, "invalid_body", "Corpo deve conter um único objeto JSON")
		return false
	}
	return true
}
