ALTER TABLE sessions
	ADD device text NOT NULL DEFAULT '', -- such as "Chrome, Android", to tell them apart
	-- Who was allowed in: a keyed hash of the email, so that leaving the list ends the session
	-- without the email being kept. NULL in the local login.
	ADD access bytea CHECK (length(access) = 32);

-- The previous version of the app asks for the first two columns by name.
DROP FUNCTION auth_session;
CREATE FUNCTION auth_session(p_token_hash bytea, p_lifetime interval)
RETURNS TABLE (session_id uuid, session_user_id uuid, session_access bytea, session_created_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
BEGIN
	UPDATE sessions SET last_seen_at = now(), expires_at = now() + p_lifetime
	WHERE token_hash = p_token_hash AND expires_at > now() AND last_seen_at < now() - interval '1 hour';

	RETURN QUERY SELECT s.id, s.user_id, s.access, s.created_at FROM sessions s
	WHERE s.token_hash = p_token_hash AND s.expires_at > now();
END $$;
REVOKE ALL ON FUNCTION auth_session FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_session TO comanda_app;

-- The IDs of what the user deleted. A phone may still have one of them waiting for a
-- connection, and it must not bring it back.
CREATE TABLE deleted (
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	id         uuid NOT NULL,
	deleted_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id)
);
ALTER TABLE deleted ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON deleted TO comanda_app USING (user_id = app_user_id());
GRANT SELECT, INSERT, DELETE ON deleted TO comanda_app;

-- Deleting the account removes everything else with it.
GRANT DELETE ON users TO comanda_app;
