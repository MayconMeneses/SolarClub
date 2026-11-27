-- Bootstrap de papéis para CI (equivalente ao scripts/dev-db.ps1 init). Rodar como superuser do serviço
-- PostgreSQL efêmero do CI. Senhas vêm de variáveis psql (-v), nunca deste arquivo.
CREATE ROLE solar_owner LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD :'owner_password';
CREATE ROLE app_runtime NOLOGIN NOSUPERUSER NOBYPASSRLS;
CREATE ROLE solar_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS INHERIT PASSWORD :'app_password';
GRANT app_runtime TO solar_app;
CREATE DATABASE solar_test OWNER solar_owner;
REVOKE ALL ON DATABASE solar_test FROM PUBLIC;
GRANT CONNECT ON DATABASE solar_test TO solar_app;
