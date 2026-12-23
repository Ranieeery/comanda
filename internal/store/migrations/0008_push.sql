-- Signs the notifications of a user. The devices only accept the ones signed with it.
CREATE TABLE push_keys (
	user_id uuid PRIMARY KEY REFERENCES users ON DELETE CASCADE,
	key     bytea NOT NULL CHECK (length(key) = 32)
);

-- The devices that want notifications. The end of a session ends them too.
ALTER TABLE sessions ADD UNIQUE (user_id, id);
CREATE TABLE push_devices (
	user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	session_id  uuid NOT NULL,
	endpoint    text NOT NULL CHECK (length(endpoint) BETWEEN 1 AND 1000),
	public_key  bytea NOT NULL CHECK (length(public_key) = 65),
	secret      bytea NOT NULL CHECK (length(secret) = 16),
	notified_on date, -- the last day that was already looked at
	PRIMARY KEY (user_id, session_id),
	FOREIGN KEY (user_id, session_id) REFERENCES sessions (user_id, id) ON DELETE CASCADE
);

ALTER TABLE push_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE push_devices ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON push_keys TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON push_devices TO comanda_app USING (user_id = app_user_id());
GRANT SELECT, INSERT ON push_keys TO comanda_app;
GRANT SELECT, INSERT, DELETE ON push_devices TO comanda_app;
GRANT UPDATE (endpoint, public_key, secret, notified_on) ON push_devices TO comanda_app;

-- The daily job has no user. This tells whom to look at, and nothing else about them.
CREATE FUNCTION push_users() RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp
AS $$ SELECT DISTINCT user_id FROM push_devices ORDER BY user_id $$;
REVOKE ALL ON FUNCTION push_users FROM PUBLIC;
GRANT EXECUTE ON FUNCTION push_users TO comanda_app;
