-- The lock of the app in a device: after some minutes without use, the session only works again
-- when the device proves that the person unlocked it.
CREATE TABLE locks (
	user_id         uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	session_id      uuid NOT NULL,
	challenge       bytea CHECK (length(challenge) = 32), -- to be answered once
	challenge_until timestamptz,
	credential      bytea CHECK (length(credential) BETWEEN 1 AND 1023), -- NULL while the lock is off
	public_key      bytea CHECK (length(public_key) BETWEEN 1 AND 2000),
	unlocked_until  timestamptz,
	PRIMARY KEY (user_id, session_id),
	FOREIGN KEY (user_id, session_id) REFERENCES sessions (user_id, id) ON DELETE CASCADE,
	CHECK ((challenge IS NULL) = (challenge_until IS NULL)),
	CHECK ((credential IS NULL) = (public_key IS NULL) AND (credential IS NULL) = (unlocked_until IS NULL))
);
ALTER TABLE locks ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON locks TO comanda_app USING (user_id = app_user_id());
GRANT SELECT, INSERT, DELETE ON locks TO comanda_app;
GRANT UPDATE (session_id, challenge, challenge_until, credential, public_key, unlocked_until) ON locks TO comanda_app;

-- The previous version of the app asks for the first four columns by name, and does not know
-- the lock. Using an open session keeps it open. The app locks after 5 minutes, and here it is 7
-- because the app and this function only tell and record the use once a minute.
DROP FUNCTION auth_session;
CREATE FUNCTION auth_session(p_token_hash bytea, p_lifetime interval)
RETURNS TABLE (session_id uuid, session_user_id uuid, session_access bytea, session_created_at timestamptz,
	session_lock bytea, session_locked boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
BEGIN
	UPDATE sessions SET last_seen_at = now(), expires_at = now() + p_lifetime
	WHERE token_hash = p_token_hash AND expires_at > now() AND last_seen_at < now() - interval '1 hour';

	UPDATE locks l SET unlocked_until = now() + interval '7 minutes' FROM sessions s
	WHERE s.token_hash = p_token_hash AND s.expires_at > now() AND l.user_id = s.user_id AND l.session_id = s.id
		AND l.unlocked_until > now() AND l.unlocked_until < now() + interval '6 minutes';

	RETURN QUERY SELECT s.id, s.user_id, s.access, s.created_at, l.credential, coalesce(l.unlocked_until <= now(), false)
	FROM sessions s LEFT JOIN locks l ON l.user_id = s.user_id AND l.session_id = s.id
	WHERE s.token_hash = p_token_hash AND s.expires_at > now();
END $$;
REVOKE ALL ON FUNCTION auth_session FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_session TO comanda_app;
