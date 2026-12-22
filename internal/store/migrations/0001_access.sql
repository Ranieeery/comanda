-- The app connects as comanda_app, which owns nothing. PostgreSQL does not apply Row-Level
-- Security to the owner of a table, so the owner is used only to migrate.
DO $$
BEGIN
	IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'comanda_app') THEN
		RAISE EXCEPTION 'role comanda_app does not exist'
			USING HINT = 'Create it once: CREATE ROLE comanda_app LOGIN PASSWORD ''...''';
	END IF;
END $$;

GRANT USAGE ON SCHEMA public TO comanda_app;
GRANT SELECT ON schema_migrations TO comanda_app;
