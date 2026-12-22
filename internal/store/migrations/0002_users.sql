-- The user of the current transaction, set by Store.as. Without one it is NULL, which matches
-- no row. After a transaction ends the setting goes back to '', hence the nullif.
CREATE FUNCTION app_user_id() RETURNS uuid
LANGUAGE sql STABLE
AS $$ SELECT nullif(current_setting('app.user_id', true), '')::uuid $$;

CREATE TABLE users (
	id         uuid PRIMARY KEY DEFAULT uuidv7(),
	name       text NOT NULL,
	timezone   text NOT NULL DEFAULT 'America/Sao_Paulo',
	created_at timestamptz NOT NULL DEFAULT now()
);

-- How a user proves who they are. Kept apart from users so that another kind of login can be
-- added without a migration of the existing ones.
CREATE TABLE identities (
	provider   text NOT NULL,
	subject    text NOT NULL, -- the stable ID given by the provider, never the email
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (provider, subject)
);
CREATE INDEX ON identities (user_id);

CREATE TABLE sessions (
	id           uuid PRIMARY KEY DEFAULT uuidv7(),
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	token_hash   bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32), -- SHA-256, never the token
	created_at   timestamptz NOT NULL DEFAULT now(),
	last_seen_at timestamptz NOT NULL DEFAULT now(),
	expires_at   timestamptz NOT NULL
);
CREATE INDEX ON sessions (user_id);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_rows ON users TO comanda_app USING (id = app_user_id());
CREATE POLICY own_rows ON identities TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON sessions TO comanda_app USING (user_id = app_user_id());

GRANT SELECT ON users, identities TO comanda_app;
GRANT SELECT, INSERT, DELETE ON sessions TO comanda_app;

-- Signing in and recognizing a session happen before the user is known, so the policies above
-- would hide every row. These two functions are the only way around them: they run as the
-- owner and return only what the login needs.

CREATE FUNCTION auth_sign_in(p_provider text, p_subject text, p_name text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
DECLARE
	found_id uuid;
BEGIN
	-- Two first logins at the same time must not create two users.
	PERFORM pg_advisory_xact_lock(hashtextextended(p_provider || ':' || p_subject, 0));
	SELECT user_id INTO found_id FROM identities WHERE provider = p_provider AND subject = p_subject;
	IF found_id IS NULL THEN
		INSERT INTO users (name) VALUES (p_name) RETURNING id INTO found_id;
		INSERT INTO identities (provider, subject, user_id) VALUES (p_provider, p_subject, found_id);
	END IF;
	RETURN found_id;
END $$;

-- Each use of a session extends it, at most once per hour to avoid a write per request.
CREATE FUNCTION auth_session(p_token_hash bytea, p_lifetime interval)
RETURNS TABLE (session_id uuid, session_user_id uuid)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
BEGIN
	UPDATE sessions SET last_seen_at = now(), expires_at = now() + p_lifetime
	WHERE token_hash = p_token_hash AND expires_at > now() AND last_seen_at < now() - interval '1 hour';

	RETURN QUERY SELECT s.id, s.user_id FROM sessions s
	WHERE s.token_hash = p_token_hash AND s.expires_at > now();
END $$;

REVOKE ALL ON FUNCTION auth_sign_in, auth_session FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_sign_in, auth_session TO comanda_app;
