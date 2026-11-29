-- PROVISÓRIO (docs/adr/0018): custos simples por projeto (Release 2). Regra de pronto: "custo mantém origem e
-- estado": a origem não muda depois de criada e o estado só avança (estimado → comprometido → pago).

-- +goose Up
CREATE TABLE project_costs (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  project_id               uuid        NOT NULL,
  description              text        NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 200),
  category                 text        NOT NULL CHECK (category IN ('equipment', 'labor', 'service', 'logistics', 'fee', 'other')),
  origin                   text        NOT NULL CHECK (origin IN ('manual', 'supplier_quote', 'invoice', 'receipt', 'contract')),
  origin_ref               text        NULL CHECK (origin_ref IS NULL OR length(btrim(origin_ref)) BETWEEN 1 AND 100),
  amount_cents             bigint      NOT NULL CHECK (amount_cents > 0 AND amount_cents <= 100000000000),
  status                   text        NOT NULL DEFAULT 'estimated'
                                       CHECK (status IN ('estimated', 'committed', 'paid', 'cancelled')),
  paid_on                  date        NULL,
  committed_at             timestamptz NULL,
  closed_at                timestamptz NULL,
  version                  integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT project_costs_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT project_costs_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects (tenant_id, id),
  CONSTRAINT project_costs_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  -- Origem documental exige a referência (número do orçamento, da nota ou do recibo).
  CONSTRAINT project_costs_origin_ref_ck CHECK (origin = 'manual' OR origin_ref IS NOT NULL),
  CONSTRAINT project_costs_paid_ck CHECK ((status = 'paid') = (paid_on IS NOT NULL)),
  CONSTRAINT project_costs_committed_ck CHECK (status = 'estimated' OR status = 'cancelled' OR committed_at IS NOT NULL),
  CONSTRAINT project_costs_closed_ck CHECK ((status IN ('paid', 'cancelled')) = (closed_at IS NOT NULL))
);
CREATE INDEX project_costs_project_idx ON project_costs (tenant_id, project_id, status);
CREATE TRIGGER project_costs_updated_at BEFORE UPDATE ON project_costs FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Transições permitidas: estimated → committed | cancelled; committed → paid | cancelled. Pago e cancelado são
-- definitivos (nenhuma coluna muda). Origem nunca muda. Valor e descrição só mudam enquanto estimado.
-- +goose StatementBegin
CREATE FUNCTION project_costs_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status IN ('paid', 'cancelled') THEN
    RAISE EXCEPTION 'custo % é definitivo', OLD.status USING ERRCODE = 'check_violation';
  END IF;
  IF NEW.origin IS DISTINCT FROM OLD.origin OR NEW.origin_ref IS DISTINCT FROM OLD.origin_ref
     OR NEW.project_id IS DISTINCT FROM OLD.project_id OR NEW.created_by_membership_id IS DISTINCT FROM OLD.created_by_membership_id THEN
    RAISE EXCEPTION 'origem do custo não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF NOT (NEW.status = OLD.status
          OR (OLD.status = 'estimated' AND NEW.status IN ('committed', 'cancelled'))
          OR (OLD.status = 'committed' AND NEW.status IN ('paid', 'cancelled'))) THEN
    RAISE EXCEPTION 'transição de custo % → % não permitida', OLD.status, NEW.status USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.status <> 'estimated' AND (NEW.amount_cents IS DISTINCT FROM OLD.amount_cents
     OR NEW.description IS DISTINCT FROM OLD.description OR NEW.category IS DISTINCT FROM OLD.category) THEN
    RAISE EXCEPTION 'custo comprometido não muda de valor' USING ERRCODE = 'check_violation';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER project_costs_guard BEFORE UPDATE ON project_costs FOR EACH ROW EXECUTE FUNCTION project_costs_guard();

GRANT SELECT, INSERT, UPDATE ON project_costs TO app_runtime;
ALTER TABLE project_costs ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_costs FORCE ROW LEVEL SECURITY;
CREATE POLICY project_costs_tenant ON project_costs FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- H30: custos são valores; só quem já lê custos (proprietário, administrador, financeiro) registra.
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO permissions (code, description) VALUES ('project.cost.write', 'Registrar e acompanhar custos do projeto');
INSERT INTO permission_grants (role_id, tenant_id, permission_code, scope)
SELECT r.id, NULL, 'project.cost.write', 'tenant'
FROM roles r WHERE r.tenant_id IS NULL AND r.key IN ('owner', 'administrator', 'finance');
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE permission_grants NO FORCE ROW LEVEL SECURITY;
DELETE FROM permission_grants WHERE permission_code = 'project.cost.write';
ALTER TABLE permission_grants FORCE ROW LEVEL SECURITY;
DELETE FROM permissions WHERE code = 'project.cost.write';
DROP TABLE IF EXISTS project_costs;
DROP FUNCTION IF EXISTS project_costs_guard();
