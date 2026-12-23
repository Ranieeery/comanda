-- PostgreSQL checks foreign keys without applying Row-Level Security, so a plain reference to
-- an ID could point to a row of another user. Every key and reference below includes user_id,
-- which makes that impossible.

CREATE TABLE accounts (
	id         uuid NOT NULL DEFAULT uuidv7(),
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	kind       text NOT NULL CHECK (kind IN ('checking', 'credit_card')),
	name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id)
);
-- This collation ignores the case of accented letters on any server.
CREATE UNIQUE INDEX ON accounts (user_id, lower(name COLLATE pg_c_utf8));

CREATE TABLE categories (
	id         uuid NOT NULL DEFAULT uuidv7(),
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id)
);
CREATE UNIQUE INDEX ON categories (user_id, lower(name COLLATE pg_c_utf8));

CREATE TABLE transactions (
	id           uuid NOT NULL, -- chosen by the device, so that sending twice does not duplicate
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id   uuid NOT NULL,
	category_id  uuid,
	date         date NOT NULL CHECK (date BETWEEN '2000-01-01' AND '2099-12-31'),
	amount_cents bigint NOT NULL -- negative when money goes out, as in an OFX file
		CHECK (amount_cents <> 0 AND abs(amount_cents) <= 100000000000),
	description  text NOT NULL CHECK (length(description) BETWEEN 1 AND 200),
	created_at   timestamptz NOT NULL DEFAULT now(),
	updated_at   timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id),
	FOREIGN KEY (user_id, account_id) REFERENCES accounts,
	FOREIGN KEY (user_id, category_id) REFERENCES categories ON DELETE SET NULL (category_id)
);
CREATE INDEX ON transactions (user_id, date);
CREATE INDEX ON transactions (user_id, account_id);
CREATE INDEX ON transactions (user_id, category_id);

ALTER TABLE accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE transactions ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_rows ON accounts TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON categories TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON transactions TO comanda_app USING (user_id = app_user_id());

GRANT SELECT, INSERT, DELETE ON accounts, categories, transactions TO comanda_app;
GRANT UPDATE (name) ON accounts, categories TO comanda_app;
GRANT UPDATE (account_id, category_id, date, amount_cents, description, updated_at) ON transactions TO comanda_app;

-- A new user starts with these categories, and can rename or delete them.
CREATE FUNCTION default_categories() RETURNS SETOF text
LANGUAGE sql IMMUTABLE
AS $$ SELECT unnest(ARRAY['Mercado', 'Restaurantes', 'Transporte', 'Moradia', 'Saúde', 'Lazer',
	'Compras', 'Assinaturas', 'Educação', 'Renda']) $$;

INSERT INTO categories (user_id, name) SELECT id, default_categories() FROM users;

-- Same as in 0002, plus the categories.
CREATE OR REPLACE FUNCTION auth_sign_in(p_provider text, p_subject text, p_name text) RETURNS uuid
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
		INSERT INTO categories (user_id, name) SELECT found_id, default_categories();
	END IF;
	RETURN found_id;
END $$;
