-- PROVISÓRIO (docs/adr/0005): par pai-filho mínimo só para provar FKs compostas e RLS em tabela de negócio.
-- Os campos definitivos de cliente/contato virão do Pacote de Especificação do MVP; a evolução será
-- feita por migrations novas (expand/contract), nunca editando esta.

-- +goose Up
CREATE TABLE customers (
  id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id           uuid        NOT NULL REFERENCES tenants (id),
  kind                text        NOT NULL CHECK (kind IN ('person', 'company')),
  display_name        text        NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 200),
  owner_membership_id uuid        NULL,
  version             integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT customers_tenant_id_uq UNIQUE (tenant_id, id),
  CONSTRAINT customers_owner_fk FOREIGN KEY (tenant_id, owner_membership_id)
    REFERENCES tenant_memberships (tenant_id, id)
);
CREATE INDEX customers_tenant_name_idx ON customers (tenant_id, display_name);
CREATE TRIGGER customers_updated_at BEFORE UPDATE ON customers FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE contacts (
  id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid        NOT NULL REFERENCES tenants (id),
  customer_id uuid        NOT NULL,
  name        text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
  email       text        NULL CHECK (email IS NULL OR (length(email) <= 320 AND position('@' IN email) > 1)),
  phone       text        NULL CHECK (phone IS NULL OR length(phone) <= 30),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT contacts_tenant_id_uq UNIQUE (tenant_id, id),
  -- FK composta: o contato só pode apontar para cliente da mesma empresa.
  CONSTRAINT contacts_customer_fk FOREIGN KEY (tenant_id, customer_id)
    REFERENCES customers (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX contacts_customer_idx ON contacts (tenant_id, customer_id);
CREATE TRIGGER contacts_updated_at BEFORE UPDATE ON contacts FOR EACH ROW EXECUTE FUNCTION set_updated_at();

GRANT SELECT, INSERT, UPDATE, DELETE ON customers, contacts TO app_runtime;

ALTER TABLE customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers FORCE ROW LEVEL SECURITY;
CREATE POLICY customers_tenant ON customers FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts FORCE ROW LEVEL SECURITY;
CREATE POLICY contacts_tenant ON contacts FOR ALL
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE IF EXISTS contacts;
DROP TABLE IF EXISTS customers;
