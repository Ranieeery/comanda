-- Someone who used the card of the user or shares an expense. Only the name is kept.
CREATE TABLE people (
	id         uuid NOT NULL DEFAULT uuidv7(),
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 30),
	color      smallint NOT NULL CHECK (color BETWEEN 0 AND 2), -- of the paper of the tab
	closed     boolean NOT NULL DEFAULT false,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id)
);
CREATE UNIQUE INDEX ON people (user_id, lower(name));

-- The part of a transaction that belongs to someone else. In a refund, it is what the person
-- gets back. The rest is of the user.
CREATE TABLE shares (
	user_id        uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	transaction_id uuid NOT NULL,
	person_id      uuid NOT NULL,
	amount_cents   bigint NOT NULL CHECK (amount_cents BETWEEN 1 AND 100000000000),
	PRIMARY KEY (user_id, transaction_id, person_id),
	FOREIGN KEY (user_id, transaction_id) REFERENCES transactions ON DELETE CASCADE,
	FOREIGN KEY (user_id, person_id) REFERENCES people
);
CREATE INDEX ON shares (user_id, person_id);

-- A repayment is money that someone gave back. It reduces the tab, and is not income.
ALTER TABLE transactions
	DROP CONSTRAINT transactions_kind_check,
	ADD CONSTRAINT transactions_kind_check CHECK (kind IN ('expense', 'income', 'refund', 'transfer', 'repayment')),
	ADD person_id uuid,
	ADD FOREIGN KEY (user_id, person_id) REFERENCES people,
	ADD CHECK ((kind = 'repayment') = (person_id IS NOT NULL));
CREATE INDEX ON transactions (user_id, person_id);

ALTER TABLE people ENABLE ROW LEVEL SECURITY;
ALTER TABLE shares ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON people TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON shares TO comanda_app USING (user_id = app_user_id());

GRANT SELECT, INSERT, DELETE ON people, shares TO comanda_app;
GRANT UPDATE (name, closed) ON people TO comanda_app;
GRANT UPDATE (person_id) ON transactions TO comanda_app;
