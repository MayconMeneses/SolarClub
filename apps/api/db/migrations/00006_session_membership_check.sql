-- Correção de segurança: a sessão só entrega o tenant ativo se o membership do usuário nesse tenant
-- e o próprio tenant continuarem ativos. Sem isso, membro suspenso/revogado manteria acesso aos dados
-- da empresa até a sessão expirar (Especificação Técnica §13.4: sessão reutilizada após mudança de papel).
-- A sessão continua válida para o usuário (ele pode escolher outra empresa), mas sem tenant.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, user_id uuid, active_tenant_id uuid, idle_expires_at timestamptz, absolute_expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT s.id, s.user_id,
         CASE WHEN m.id IS NOT NULL AND t.id IS NOT NULL THEN s.active_tenant_id END,
         s.idle_expires_at, s.absolute_expires_at
  FROM public.auth_sessions s
  JOIN public.users u ON u.id = s.user_id
  LEFT JOIN public.tenant_memberships m
         ON m.tenant_id = s.active_tenant_id AND m.user_id = s.user_id AND m.status = 'active'
  LEFT JOIN public.tenants t
         ON t.id = s.active_tenant_id AND t.status = 'active'
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.idle_expires_at > now()
    AND s.absolute_expires_at > now()
    AND u.status = 'active'
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, user_id uuid, active_tenant_id uuid, idle_expires_at timestamptz, absolute_expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
  SELECT s.id, s.user_id, s.active_tenant_id, s.idle_expires_at, s.absolute_expires_at
  FROM public.auth_sessions s
  JOIN public.users u ON u.id = s.user_id
  WHERE s.token_hash = p_token_hash
    AND s.revoked_at IS NULL
    AND s.idle_expires_at > now()
    AND s.absolute_expires_at > now()
    AND u.status = 'active'
$$;
-- +goose StatementEnd
