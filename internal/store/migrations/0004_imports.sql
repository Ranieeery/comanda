-- A purchase split into instalments. Its future instalments exist from the start as expected
-- transactions, and an import confirms them one by one.
CREATE TABLE plans (
	id          uuid NOT NULL DEFAULT uuidv7(),
	user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id  uuid NOT NULL,
	import_id   uuid, -- the import that created it
	description text NOT NULL CHECK (length(description) BETWEEN 1 AND 200),
	store       text NOT NULL,
	count       smallint NOT NULL CHECK (count BETWEEN 2 AND 99),
	created_at  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id),
	FOREIGN KEY (user_id, account_id) REFERENCES accounts ON DELETE CASCADE
);
CREATE INDEX ON plans (user_id, account_id, store);

ALTER TABLE transactions
	-- The default only serves the previous version of the app while this one is being published.
	ADD kind text NOT NULL DEFAULT 'expense' CHECK (kind IN ('expense', 'income', 'refund', 'transfer')),
	ADD store text NOT NULL DEFAULT '', -- see statement.Store
	ADD plan_id uuid,
	ADD installment smallint,
	ADD expected boolean NOT NULL DEFAULT false,
	ADD FOREIGN KEY (user_id, plan_id) REFERENCES plans ON DELETE CASCADE,
	ADD UNIQUE (user_id, plan_id, installment),
	ADD CHECK ((plan_id IS NULL) = (installment IS NULL)),
	ADD CHECK (plan_id IS NOT NULL OR NOT expected);

-- The same as statement.Store, for what was recorded before.
UPDATE transactions t SET
	store = CASE WHEN length(old.letters) >= 3 THEN old.letters ELSE regexp_replace(old.plain, '[^[:alnum:]]', '', 'g') END,
	kind = CASE WHEN amount_cents < 0 THEN 'expense' WHEN old.account_kind = 'credit_card' THEN 'refund' ELSE 'income' END
FROM (
	SELECT user_id, id, account_kind, plain, regexp_replace(plain, '[^[:alpha:]]', '', 'g') AS letters
	FROM (
		SELECT t.user_id, t.id, a.kind AS account_kind, lower(normalize(replace(t.description, '&', 'e'), NFD)) AS plain
		FROM transactions t JOIN accounts a ON a.user_id = t.user_id AND a.id = t.account_id
	) x
) old
WHERE old.user_id = t.user_id AND old.id = t.id;

-- A later migration has to fix and then check that the kind agrees with the sign. The previous
-- version of the app does not know the column, and still runs while this one is published.
CREATE INDEX ON transactions (user_id, store);

CREATE TABLE imports (
	id         uuid NOT NULL, -- chosen by the device, so that sending twice imports once
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id uuid NOT NULL,
	date_from  date NOT NULL,
	date_to    date NOT NULL,
	created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
	PRIMARY KEY (user_id, id),
	FOREIGN KEY (user_id, account_id) REFERENCES accounts ON DELETE CASCADE
);
CREATE INDEX ON imports (user_id, account_id, created_at);

-- Remembers every entry of the imported files, including the ones that the user left out or
-- deleted later, so that they do not come back. It is also what undoes an import.
CREATE TABLE import_entries (
	user_id        uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id     uuid NOT NULL,
	key            text NOT NULL CHECK (key ~ '^[0-9a-f]{64}$'), -- see statement.Item
	import_id      uuid NOT NULL,
	action         text NOT NULL CHECK (action IN ('create', 'link', 'ignore')),
	-- Not a reference: deleting a transaction and undoing that brings back the same ID, which
	-- still belongs to this entry.
	transaction_id uuid,
	before         jsonb, -- what a link changed in the transaction
	PRIMARY KEY (user_id, account_id, key),
	FOREIGN KEY (user_id, import_id) REFERENCES imports ON DELETE CASCADE,
	CHECK ((action = 'link') = (before IS NOT NULL))
);
CREATE INDEX ON import_entries (user_id, import_id);
CREATE UNIQUE INDEX ON import_entries (user_id, transaction_id);

ALTER TABLE plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE imports ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_entries ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_rows ON plans TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON imports TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON import_entries TO comanda_app USING (user_id = app_user_id());

GRANT SELECT, INSERT, DELETE ON plans, imports TO comanda_app;
GRANT SELECT, INSERT ON import_entries TO comanda_app;
GRANT UPDATE (kind, store, plan_id, installment, expected) ON transactions TO comanda_app;
