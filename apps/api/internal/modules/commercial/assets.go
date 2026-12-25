package commercial

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"integradoras/api/db/generated/dbgen"
	"integradoras/api/internal/httpapi/apitypes"
	"integradoras/api/internal/platform/audit"
	"integradoras/api/internal/platform/httpserver"
)

// Equipamentos com número de série (docs/adr/0024). Leitura no alcance do projeto; escrita com project.asset.write.
// O serial registrado não muda: substituir guarda o anterior e liga os dois; registro errado é anulado com motivo.
// Cada operação grava evento de ativo (só inclusão) e auditoria.

func (h *Handlers) listProjectAssets(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	ev := audit.Event{Action: "project.asset.list", ResourceType: "project", ResourceID: &id}
	var out apitypes.AssetList
	err := h.inProject(r, p, "project.record.read", id, func(ctx context.Context, q *dbgen.Queries, _ projAccess) error {
		var err error
		out.Items, err = loadAssets(ctx, q, id, nil)
		return err
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

type assetFields struct{ manufacturer, model, serial string }

func validAssetFields(manufacturer, model, serial string) (assetFields, error) {
	var f assetFields
	var err error
	if f.manufacturer, err = requiredText("manufacturer", manufacturer, 120); err != nil {
		return f, err
	}
	if f.model, err = requiredText("model", model, 120); err != nil {
		return f, err
	}
	if f.serial, err = requiredText("serial", serial, 80); err != nil {
		return f, err
	}
	return f, nil
}

func (h *Handlers) registerProjectAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	var req apitypes.AssetCreate
	if !decodeFull(w, r, &req, "kind", "manufacturer", "model", "serial", "installation_id") {
		return
	}
	id := mustV7()
	ev := audit.Event{Action: "project.asset.register", ResourceType: "serialized_asset", ResourceID: &id}
	var out apitypes.Asset
	err := h.inProject(r, p, "project.asset.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		if !req.Kind.Valid() {
			return invalidError{"kind", "invalid"}
		}
		f, err := validAssetFields(req.Manufacturer, req.Model, req.Serial)
		if err != nil {
			return err
		}
		if req.InstallationId != nil {
			ok, err := q.AssetInstallationOK(ctx, dbgen.AssetInstallationOKParams{ProjectID: projectID, ID: *req.InstallationId})
			if err != nil {
				return err
			}
			if !ok {
				return invalidError{"installation_id", "not_found"}
			}
		}
		if err := createAsset(ctx, q, dbgen.AssetCreateParams{ID: id, ProjectID: projectID, InstallationID: req.InstallationId,
			Kind: string(req.Kind), Manufacturer: f.manufacturer, Model: f.model, Serial: f.serial,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := q.AssetEvent(ctx, dbgen.AssetEventParams{ID: mustV7(), AssetID: id, Kind: "registered", ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneAsset(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) replaceProjectAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	oldID, ok := pathUUID(w, r, "assetId")
	if !ok {
		return
	}
	var req apitypes.AssetReplace
	if !decodeFull(w, r, &req, "version", "reason", "manufacturer", "model", "serial") {
		return
	}
	newID := mustV7()
	ev := audit.Event{Action: "project.asset.replace", ResourceType: "serialized_asset", ResourceID: &oldID}
	var out apitypes.Asset
	err := h.inProject(r, p, "project.asset.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := lockInstalledAsset(ctx, q, projectID, oldID, req.Version)
		if err != nil {
			return err
		}
		reason, err := requiredText("reason", req.Reason, 500)
		if err != nil {
			return err
		}
		f, err := validAssetFields(req.Manufacturer, req.Model, req.Serial)
		if err != nil {
			return err
		}
		if err := closeAsset(ctx, q, oldID, "replaced", reason, cur.Version); err != nil {
			return err
		}
		if err := createAsset(ctx, q, dbgen.AssetCreateParams{ID: newID, ProjectID: projectID, InstallationID: cur.InstallationID,
			Kind: cur.Kind, Manufacturer: f.manufacturer, Model: f.model, Serial: f.serial, ReplacesAssetID: &oldID,
			CreatedByMembershipID: a.membership}); err != nil {
			return err
		}
		if err := q.AssetEvent(ctx, dbgen.AssetEventParams{ID: mustV7(), AssetID: oldID, Kind: "replaced", RelatedAssetID: &newID,
			Reason: &reason, ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if err := q.AssetEvent(ctx, dbgen.AssetEventParams{ID: mustV7(), AssetID: newID, Kind: "replacement", RelatedAssetID: &oldID,
			Reason: &reason, ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneAsset(ctx, q, projectID, newID); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusCreated, out) })
}

func (h *Handlers) voidProjectAsset(w http.ResponseWriter, r *http.Request) {
	p, ok := requireTenant(w, r)
	if !ok {
		return
	}
	projectID, ok := pathUUID(w, r, "projectId")
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "assetId")
	if !ok {
		return
	}
	var req apitypes.AssetVoid
	if !decodeFull(w, r, &req, "version", "reason") {
		return
	}
	ev := audit.Event{Action: "project.asset.void", ResourceType: "serialized_asset", ResourceID: &id}
	var out apitypes.Asset
	err := h.inProject(r, p, "project.asset.write", projectID, func(ctx context.Context, q *dbgen.Queries, a projAccess) error {
		cur, err := lockInstalledAsset(ctx, q, projectID, id, req.Version)
		if err != nil {
			return err
		}
		reason, err := requiredText("reason", req.Reason, 500)
		if err != nil {
			return err
		}
		if err := closeAsset(ctx, q, id, "voided", reason, cur.Version); err != nil {
			return err
		}
		if err := q.AssetEvent(ctx, dbgen.AssetEventParams{ID: mustV7(), AssetID: id, Kind: "voided", Reason: &reason,
			ActorMembershipID: a.membership}); err != nil {
			return err
		}
		if err := notifyPortalProject(ctx, q, projectID); err != nil {
			return err
		}
		if out, err = oneAsset(ctx, q, projectID, id); err != nil {
			return err
		}
		return success(ctx, q, p, ev)
	})
	h.respond(w, r, p, ev, err, func() { httpserver.WriteJSON(w, http.StatusOK, out) })
}

// createAsset traduz o serial repetido (instalado em outro lugar da empresa) em 409, sem dizer onde.
func createAsset(ctx context.Context, q *dbgen.Queries, params dbgen.AssetCreateParams) error {
	err := q.AssetCreate(ctx, params)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "serialized_assets_serial_installed" {
		return conflictError{"serial_in_use", "Este número de série já está registrado como instalado. Confira o número ou substitua o equipamento antigo."}
	}
	return err
}

func closeAsset(ctx context.Context, q *dbgen.Queries, id uuid.UUID, status, reason string, version int32) error {
	n, err := q.AssetClose(ctx, dbgen.AssetCloseParams{Status: status, ClosedReason: &reason, ID: id, ExpectedVersion: version})
	if err != nil {
		return err
	}
	if n != 1 {
		return conflictError{"version_conflict", "O equipamento foi alterado por outra pessoa. Recarregue e tente de novo."}
	}
	return nil
}

func lockInstalledAsset(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID, version int) (dbgen.AssetLockRow, error) {
	cur, err := q.AssetLock(ctx, dbgen.AssetLockParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return cur, errNotFound
	}
	if err != nil {
		return cur, err
	}
	if cur.Status != "installed" {
		return cur, conflictError{"asset_closed", "Este equipamento já foi substituído ou anulado e não muda mais."}
	}
	if int(cur.Version) != version {
		return cur, conflictError{"version_conflict", "O equipamento foi alterado por outra pessoa. Recarregue e tente de novo."}
	}
	return cur, nil
}

func oneAsset(ctx context.Context, q *dbgen.Queries, projectID, id uuid.UUID) (apitypes.Asset, error) {
	list, err := loadAssets(ctx, q, projectID, &id)
	if err != nil {
		return apitypes.Asset{}, err
	}
	if len(list) != 1 {
		return apitypes.Asset{}, errNotFound
	}
	return list[0], nil
}

func loadAssets(ctx context.Context, q *dbgen.Queries, projectID uuid.UUID, only *uuid.UUID) ([]apitypes.Asset, error) {
	rows, err := q.AssetList(ctx, dbgen.AssetListParams{ProjectID: projectID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	events, err := q.AssetEvents(ctx, projectID)
	if err != nil {
		return nil, err
	}
	byAsset := map[uuid.UUID][]apitypes.AssetEvent{}
	for _, e := range events {
		byAsset[e.AssetID] = append(byAsset[e.AssetID], apitypes.AssetEvent{Kind: apitypes.AssetEventKind(e.Kind),
			RelatedAssetId: e.RelatedAssetID, Reason: e.Reason, ActorName: e.ActorName, OccurredAt: e.OccurredAt})
	}
	out := make([]apitypes.Asset, 0, len(rows))
	for _, a := range rows {
		ev := byAsset[a.ID]
		if ev == nil {
			ev = []apitypes.AssetEvent{}
		}
		out = append(out, apitypes.Asset{Id: a.ID, InstallationId: a.InstallationID, Kind: apitypes.AssetKind(a.Kind),
			Manufacturer: a.Manufacturer, Model: a.Model, Serial: a.Serial, Status: apitypes.AssetStatus(a.Status),
			ReplacesAssetId: a.ReplacesAssetID, ReplacedByAssetId: a.ReplacedByAssetID, ClosedReason: a.ClosedReason,
			ClosedAt: a.ClosedAt, Version: int(a.Version), CreatedAt: a.CreatedAt, Events: ev})
	}
	return out, nil
}
