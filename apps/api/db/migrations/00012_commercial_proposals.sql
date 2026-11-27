-- PROVISÓRIO (docs/adr/0011): propostas com versões imutáveis depois de enviadas (H11), dinheiro em centavos e
-- total da linha calculado e conferido pelo banco (H9), código sequencial por empresa (H8).

-- +goose Up
CREATE TABLE tenant_counters (
  tenant_id  uuid    NOT NULL REFERENCES tenants (id),
  name       text    NOT NULL CHECK (name IN ('proposal', 'project')),
  last_value bigint  NOT NULL CHECK (last_value >= 0),
  PRIMARY KEY (tenant_id, name)
);

CREATE TABLE proposals (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  opportunity_id           uuid        NOT NULL,
  code                     text        NOT NULL CHECK (code ~ '^P-[0-9]{6,}$'),
  title                    text        NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT proposals_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT proposals_code_uq UNIQUE (tenant_id, code),
  CONSTRAINT proposals_opportunity_fk FOREIGN KEY (tenant_id, opportunity_id) REFERENCES opportunities (tenant_id, id),
  CONSTRAINT proposals_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX proposals_opportunity_idx ON proposals (tenant_id, opportunity_id);

CREATE TABLE proposal_versions (
  id                       uuid        PRIMARY KEY,
  tenant_id                uuid        NOT NULL REFERENCES tenants (id),
  proposal_id              uuid        NOT NULL,
  number                   integer     NOT NULL CHECK (number >= 1),
  status                   text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent', 'accepted')),
  revision                 integer     NOT NULL DEFAULT 1 CHECK (revision >= 1),
  valid_until              date        NULL,
  notes                    text        NULL CHECK (notes IS NULL OR length(notes) <= 4000),
  subtotal_cents           bigint      NOT NULL DEFAULT 0 CHECK (subtotal_cents >= 0),
  total_cents              bigint      NOT NULL DEFAULT 0 CHECK (total_cents >= 0),
  created_by_membership_id uuid        NOT NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  sent_at                  timestamptz NULL,
  accepted_at              timestamptz NULL,
  CONSTRAINT proposal_versions_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT proposal_versions_number_uq UNIQUE (tenant_id, proposal_id, number),
  CONSTRAINT proposal_versions_proposal_fk FOREIGN KEY (tenant_id, proposal_id) REFERENCES proposals (tenant_id, id),
  CONSTRAINT proposal_versions_creator_fk FOREIGN KEY (tenant_id, created_by_membership_id)
    REFERENCES tenant_memberships (tenant_id, id),
  -- Sem desconto nesta fase (H10): total = subtotal.
  CONSTRAINT proposal_versions_total_ck CHECK (total_cents = subtotal_cents),
  CONSTRAINT proposal_versions_sent_ck CHECK (status = 'draft' OR (sent_at IS NOT NULL AND valid_until IS NOT NULL)),
  CONSTRAINT proposal_versions_accepted_ck CHECK ((status = 'accepted') = (accepted_at IS NOT NULL))
);
-- No máximo um rascunho e um aceite por proposta (H11).
CREATE UNIQUE INDEX proposal_versions_one_draft ON proposal_versions (tenant_id, proposal_id) WHERE status = 'draft';
CREATE UNIQUE INDEX proposal_versions_one_accepted ON proposal_versions (tenant_id, proposal_id) WHERE status = 'accepted';

CREATE TABLE proposal_lines (
  id               uuid           PRIMARY KEY,
  tenant_id        uuid           NOT NULL REFERENCES tenants (id),
  version_id       uuid           NOT NULL,
  position         integer        NOT NULL CHECK (position BETWEEN 1 AND 200),
  description      text           NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 300),
  quantity         numeric(14, 3) NOT NULL CHECK (quantity > 0),
  unit             text           NOT NULL CHECK (length(btrim(unit)) BETWEEN 1 AND 20),
  unit_price_cents bigint         NOT NULL CHECK (unit_price_cents BETWEEN 0 AND 100000000000),
  total_cents      bigint         NOT NULL,
  CONSTRAINT proposal_lines_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT proposal_lines_position_uq UNIQUE (tenant_id, version_id, position),
  CONSTRAINT proposal_lines_version_fk FOREIGN KEY (tenant_id, version_id) REFERENCES proposal_versions (tenant_id, id),
  -- H9: quantidade × preço arredondado para o centavo (round de numeric: metade para cima em positivos).
  CONSTRAINT proposal_lines_total_ck CHECK (total_cents = round(quantity * unit_price_cents))
);

-- Versão enviada ou aceita é imutável; a única mudança aceita é o aceite (sent → accepted).
-- +goose StatementBegin
CREATE FUNCTION proposal_versions_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  line_sum bigint;
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'draft' THEN
      RAISE EXCEPTION 'versão % não pode ser apagada', OLD.status USING ERRCODE = 'check_violation';
    END IF;
    RETURN OLD;
  END IF;
  IF NEW.proposal_id <> OLD.proposal_id OR NEW.number <> OLD.number OR NEW.tenant_id <> OLD.tenant_id THEN
    RAISE EXCEPTION 'identidade da versão não muda' USING ERRCODE = 'check_violation';
  END IF;
  IF OLD.status = 'draft' THEN
    IF NEW.status = 'accepted' THEN
      RAISE EXCEPTION 'rascunho não pode ser aceito' USING ERRCODE = 'check_violation';
    END IF;
    IF NEW.status = 'sent' THEN
      SELECT COALESCE(sum(total_cents), 0) INTO line_sum
      FROM proposal_lines WHERE tenant_id = NEW.tenant_id AND version_id = NEW.id;
      IF line_sum = 0 AND NOT EXISTS (SELECT 1 FROM proposal_lines WHERE tenant_id = NEW.tenant_id AND version_id = NEW.id) THEN
        RAISE EXCEPTION 'versão sem itens não pode ser enviada' USING ERRCODE = 'check_violation';
      END IF;
      IF NEW.subtotal_cents <> line_sum THEN
        RAISE EXCEPTION 'subtotal diferente da soma dos itens' USING ERRCODE = 'check_violation';
      END IF;
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.status = 'sent' AND NEW.status = 'accepted'
     AND NEW.revision = OLD.revision AND NEW.valid_until = OLD.valid_until
     AND NEW.notes IS NOT DISTINCT FROM OLD.notes AND NEW.subtotal_cents = OLD.subtotal_cents
     AND NEW.total_cents = OLD.total_cents AND NEW.sent_at = OLD.sent_at
     AND NEW.created_by_membership_id = OLD.created_by_membership_id AND NEW.created_at = OLD.created_at THEN
    RETURN NEW;
  END IF;
  RAISE EXCEPTION 'versão % é imutável', OLD.status USING ERRCODE = 'check_violation';
END
$$;
-- +goose StatementEnd
CREATE TRIGGER proposal_versions_guard BEFORE UPDATE OR DELETE ON proposal_versions
  FOR EACH ROW EXECUTE FUNCTION proposal_versions_guard();

-- Itens só mudam enquanto a versão é rascunho.
-- +goose StatementBegin
CREATE FUNCTION proposal_lines_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_status text;
  v_id uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.version_id ELSE NEW.version_id END;
  v_tenant uuid := CASE WHEN TG_OP = 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
BEGIN
  IF TG_OP = 'UPDATE' AND (NEW.version_id <> OLD.version_id OR NEW.tenant_id <> OLD.tenant_id) THEN
    RAISE EXCEPTION 'item não muda de versão' USING ERRCODE = 'check_violation';
  END IF;
  SELECT status INTO v_status FROM proposal_versions WHERE tenant_id = v_tenant AND id = v_id;
  IF v_status IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION 'itens de versão % são imutáveis', COALESCE(v_status, 'inexistente') USING ERRCODE = 'check_violation';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER proposal_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON proposal_lines
  FOR EACH ROW EXECUTE FUNCTION proposal_lines_guard();

GRANT SELECT, INSERT, UPDATE ON tenant_counters, proposals, proposal_versions TO app_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON proposal_lines TO app_runtime;

ALTER TABLE tenant_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_counters_tenant ON tenant_counters FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE proposals ENABLE ROW LEVEL SECURITY;
ALTER TABLE proposals FORCE ROW LEVEL SECURITY;
CREATE POLICY proposals_tenant ON proposals FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE proposal_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE proposal_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY proposal_versions_tenant ON proposal_versions FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());
ALTER TABLE proposal_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE proposal_lines FORCE ROW LEVEL SECURITY;
CREATE POLICY proposal_lines_tenant ON proposal_lines FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS proposal_lines;
DROP TABLE IF EXISTS proposal_versions;
DROP TABLE IF EXISTS proposals;
DROP TABLE IF EXISTS tenant_counters;
DROP FUNCTION IF EXISTS proposal_lines_guard();
DROP FUNCTION IF EXISTS proposal_versions_guard();
