package commercial

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/database"
	"integradoras/api/internal/platform/storage"
)

// VerifyDocumentArgs: só IDs, sem credencial nem dado pessoal (regra dos jobs, ADR 0009).
type VerifyDocumentArgs struct {
	TenantID    uuid.UUID `json:"tenant_id"`
	DocumentID  uuid.UUID `json:"document_id"`
	ActorUserID uuid.UUID `json:"actor_user_id"`
}

func (VerifyDocumentArgs) Kind() string { return "document.verify" }

// VerifyDocumentWorker roda no processo worker (Especificação §9.3, passo 7).
type VerifyDocumentWorker struct {
	river.WorkerDefaults[VerifyDocumentArgs]
	Pool    *pgxpool.Pool
	Storage storage.Runtime
	Log     *slog.Logger
}

func (w *VerifyDocumentWorker) Work(ctx context.Context, job *river.Job[VerifyDocumentArgs]) error {
	return VerifyDocument(ctx, w.Pool, w.Storage, job.Args)
}

// RegisterWorkers liga a verificação ao River (API e worker registram o mesmo tipo de job).
func RegisterWorkers(pool *pgxpool.Pool, rt storage.Runtime, log *slog.Logger) func(*river.Workers) {
	return func(ws *river.Workers) {
		river.AddWorker(ws, &VerifyDocumentWorker{Pool: pool, Storage: rt, Log: log})
		river.AddWorker(ws, &CleanupDocumentsWorker{Pool: pool, Storage: rt, Log: log})
	}
}

// VerifyDocument confere tamanho, hash, tipo real (magic bytes) e varredura do arquivo em quarentena. Idempotente:
// documento fora da quarentena não é tocado. Recusado fica registrado com o motivo; o objeto é apagado.
func VerifyDocument(ctx context.Context, pool *pgxpool.Pool, rt storage.Runtime, a VerifyDocumentArgs) error {
	if !rt.Enabled {
		return errors.New("documentos desligados neste processo")
	}
	return database.InTenantTx(ctx, pool, a.TenantID, a.ActorUserID, func(ctx context.Context, q *dbgen.Queries, _ pgx.Tx) error {
		d, err := q.DocLock(ctx, a.DocumentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || d.Status != "quarantined" {
			return err
		}
		reason, err := inspect(ctx, rt, d)
		if err != nil {
			return err // erro de leitura: o River tenta de novo
		}
		ev := audit.Event{ActorUserID: a.ActorUserID, ResourceType: "document", ResourceID: &a.DocumentID, Outcome: "success"}
		if reason != "" {
			if err := q.DocReject(ctx, dbgen.DocRejectParams{Reason: &reason, ID: a.DocumentID}); err != nil {
				return err
			}
			if err := rt.Store.Delete(ctx, d.StorageKey); err != nil {
				return err
			}
			ev.Action, ev.Reason = "document.file.reject", reason
			if err := docEvent(ctx, q, a, "document_rejected", &reason); err != nil {
				return err
			}
			return audit.Record(ctx, q, ev)
		}
		if err := q.DocMarkVerified(ctx, a.DocumentID); err != nil {
			return err
		}
		ev.Action = "document.file.verify"
		if err := docEvent(ctx, q, a, "document_verified", nil); err != nil {
			return err
		}
		return audit.Record(ctx, q, ev)
	})
}

// inspect devolve o motivo da recusa ("" = aprovado).
func inspect(ctx context.Context, rt storage.Runtime, d dbgen.DocLockRow) (string, error) {
	f, err := rt.Store.Open(ctx, d.StorageKey)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, d.DeclaredSize+1))
	f.Close()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	switch {
	case d.Size == nil || int64(len(data)) != *d.Size:
		return "size_mismatch", nil
	case !bytes.Equal(sum[:], d.Sha256):
		return "hash_mismatch", nil
	case !storage.MatchesType(d.ContentType, data[:min(len(data), 512)]):
		return "type_mismatch", nil
	case mustBeClean(d) && !storage.ImageIsClean(d.ContentType, data):
		return "image_metadata", nil
	}
	clean, reason, err := rt.Scanner.Scan(ctx, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if !clean {
		return reason, nil
	}
	return "", nil
}

// mustBeClean: nenhuma foto fica guardada com a localização, seja do chamado, da vistoria ou de outro documento
// (ADR 0034 e 0036). PDF segue como chega.
func mustBeClean(d dbgen.DocLockRow) bool {
	return d.Kind == "ticket_photo" || strings.HasPrefix(d.ContentType, "image/")
}

// docEvent registra o resultado da verificação na timeline; o autor é quem concluiu o envio (se ainda for membro).
func docEvent(ctx context.Context, q *dbgen.Queries, a VerifyDocumentArgs, kind string, reason *string) error {
	d, err := q.DocOpportunity(ctx, a.DocumentID)
	if err != nil {
		return err
	}
	if d.TicketID != nil {
		return nil // foto de chamado não entra no histórico comercial (ADR 0033)
	}
	var actor *uuid.UUID
	if m, err := q.MembershipOfUser(ctx, a.ActorUserID); err == nil {
		actor = &m
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return logEvent(ctx, q, d.OpportunityID, actor, timelineEvent{kind: kind, refID: &a.DocumentID, label: &d.OriginalName, to: reason})
}
