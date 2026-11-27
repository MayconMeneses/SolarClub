-- PROVISÓRIO (docs/adr/0005): consultas mínimas para exercitar tenancy pelo SQLC.

-- name: CreateCustomer :one
INSERT INTO customers (id, tenant_id, kind, display_name, owner_membership_id)
VALUES (@id, app_current_tenant(), @kind, @display_name, @owner_membership_id)
RETURNING id, tenant_id, kind, display_name, owner_membership_id, version, created_at, updated_at;

-- name: GetCustomer :one
SELECT id, tenant_id, kind, display_name, owner_membership_id, version, created_at, updated_at
FROM customers
WHERE tenant_id = app_current_tenant() AND id = @id;

-- name: ListCustomers :many
SELECT id, tenant_id, kind, display_name, owner_membership_id, version, created_at, updated_at
FROM customers
WHERE tenant_id = app_current_tenant()
ORDER BY display_name, id
LIMIT @max_rows;

-- Atualização otimista: só grava se a versão lida ainda for a atual.
-- name: RenameCustomer :one
UPDATE customers
SET display_name = @display_name, version = version + 1
WHERE tenant_id = app_current_tenant() AND id = @id AND version = @expected_version
RETURNING id, version;

-- name: CreateContact :one
INSERT INTO contacts (id, tenant_id, customer_id, name, email, phone)
VALUES (@id, app_current_tenant(), @customer_id, @name, @email, @phone)
RETURNING id, tenant_id, customer_id, name, email, phone, created_at, updated_at;
