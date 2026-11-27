-- Schema próprio do River (fila de jobs). As TABELAS do River são criadas e evoluídas pelo migrator do River
-- (`go run ./cmd/migrate river-up`), nunca pelo Goose (Especificação Técnica §4.3). Aqui só o schema e os
-- privilégios padrão para o papel de execução usar o que o migrator criar (ele roda como dono do schema).
-- Sem RLS nessas tabelas: argumentos de job levam só IDs, nunca PII (ADR 0009).

-- +goose Up
CREATE SCHEMA river;
GRANT USAGE ON SCHEMA river TO app_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA river GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA river GRANT USAGE, SELECT ON SEQUENCES TO app_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA river GRANT EXECUTE ON FUNCTIONS TO app_runtime;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA river REVOKE ALL ON TABLES FROM app_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA river REVOKE ALL ON SEQUENCES FROM app_runtime;
ALTER DEFAULT PRIVILEGES IN SCHEMA river REVOKE ALL ON FUNCTIONS FROM app_runtime;
DROP SCHEMA IF EXISTS river CASCADE;
