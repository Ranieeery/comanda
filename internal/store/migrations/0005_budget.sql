-- What 0004 left for later, now that no version of the app ignores the column.
UPDATE transactions t SET kind = CASE WHEN amount_cents < 0 THEN 'expense' WHEN a.kind = 'credit_card' THEN 'refund' ELSE 'income' END
FROM accounts a
WHERE a.user_id = t.user_id AND a.id = t.account_id AND t.kind <> 'transfer' AND (t.kind = 'expense') <> (t.amount_cents < 0);
ALTER TABLE transactions ADD CHECK (kind = 'transfer' OR (kind = 'expense') = (amount_cents < 0));

ALTER TABLE accounts
	ADD due_day smallint CHECK (due_day BETWEEN 1 AND 31), -- of the invoice
	ADD limit_cents bigint CHECK (limit_cents BETWEEN 1 AND 100000000000),
	ADD CHECK (kind = 'credit_card' OR (due_day IS NULL AND limit_cents IS NULL));
GRANT UPDATE (due_day, limit_cents) ON accounts TO comanda_app;

-- Months are stored as their first day. A cycle is named after the month in which its invoice
-- falls due: see package budget.

-- When an invoice closed, read from a statement or given by the user. The due day predicts the
-- others.
CREATE TABLE closings (
	user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id uuid NOT NULL,
	cycle      date NOT NULL CHECK (extract(day FROM cycle) = 1),
	closes_on  date NOT NULL,
	PRIMARY KEY (user_id, account_id, cycle),
	FOREIGN KEY (user_id, account_id) REFERENCES accounts ON DELETE CASCADE
);

-- Each of these amounts counts from a cycle on, until the next one, so that changing them does
-- not change the past.
CREATE TABLE budgets (
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	from_cycle   date NOT NULL CHECK (extract(day FROM from_cycle) = 1),
	income_cents bigint NOT NULL CHECK (income_cents BETWEEN 0 AND 100000000000),
	save_cents   bigint NOT NULL CHECK (save_cents BETWEEN 0 AND 100000000000),
	PRIMARY KEY (user_id, from_cycle)
);

CREATE TABLE fixed_expenses (
	id          uuid NOT NULL DEFAULT uuidv7(),
	user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	account_id  uuid, -- pays it. NULL when it ended and the account was deleted.
	category_id uuid,
	name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	estimated   boolean NOT NULL,
	day         smallint NOT NULL CHECK (day BETWEEN 1 AND 31),
	created_at  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id),
	FOREIGN KEY (user_id, account_id) REFERENCES accounts,
	FOREIGN KEY (user_id, category_id) REFERENCES categories ON DELETE SET NULL (category_id)
);
CREATE INDEX ON fixed_expenses (user_id, account_id);
CREATE INDEX ON fixed_expenses (user_id, category_id);

CREATE TABLE fixed_amounts (
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	fixed_id     uuid NOT NULL,
	from_cycle   date NOT NULL CHECK (extract(day FROM from_cycle) = 1),
	amount_cents bigint NOT NULL CHECK (amount_cents BETWEEN 0 AND 100000000000), -- 0 ends it
	PRIMARY KEY (user_id, fixed_id, from_cycle),
	FOREIGN KEY (user_id, fixed_id) REFERENCES fixed_expenses ON DELETE CASCADE
);

ALTER TABLE transactions
	-- The invoice in which the bank put it, or is expected to. NULL when the date tells the cycle.
	ADD cycle date CHECK (extract(day FROM cycle) = 1),
	ADD fixed_id uuid, -- the fixed expense that it pays
	ADD FOREIGN KEY (user_id, fixed_id) REFERENCES fixed_expenses ON DELETE SET NULL (fixed_id),
	ADD CHECK (fixed_id IS NULL OR plan_id IS NULL);
CREATE INDEX ON transactions (user_id, cycle);
CREATE INDEX ON transactions (user_id, fixed_id);

ALTER TABLE closings ENABLE ROW LEVEL SECURITY;
ALTER TABLE budgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE fixed_expenses ENABLE ROW LEVEL SECURITY;
ALTER TABLE fixed_amounts ENABLE ROW LEVEL SECURITY;

CREATE POLICY own_rows ON closings TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON budgets TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON fixed_expenses TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON fixed_amounts TO comanda_app USING (user_id = app_user_id());

GRANT SELECT, INSERT, DELETE ON closings, budgets, fixed_expenses, fixed_amounts TO comanda_app;
GRANT UPDATE (cycle, closes_on) ON closings TO comanda_app;
GRANT UPDATE (from_cycle, income_cents, save_cents) ON budgets TO comanda_app;
GRANT UPDATE (account_id, category_id, name, estimated, day) ON fixed_expenses TO comanda_app;
GRANT UPDATE (from_cycle, amount_cents) ON fixed_amounts TO comanda_app;
GRANT UPDATE (cycle, fixed_id) ON transactions TO comanda_app;

-- What an import taught about the invoices, to undo it.
ALTER TABLE imports ADD learned jsonb;
GRANT UPDATE (learned) ON imports TO comanda_app;

-- The statements of cards already imported tell the closings, and the invoice of each entry. A
-- statement goes from one closing to the next, seven days before the due date.
CREATE TEMP TABLE invoices ON COMMIT DROP AS
SELECT i.user_id, i.account_id, i.id, i.date_from, i.date_to, i.created_at, date_trunc('month', i.date_to + 7)::date AS cycle
FROM imports i JOIN accounts a ON a.user_id = i.user_id AND a.id = i.account_id
WHERE a.kind = 'credit_card' AND i.date_to - i.date_from >= 20
	AND date_trunc('month', i.date_from + 7) = date_trunc('month', i.date_to + 7) - interval '1 month';

INSERT INTO closings (user_id, account_id, cycle, closes_on)
SELECT DISTINCT ON (user_id, account_id, cycle) user_id, account_id, cycle, closes_on
FROM (
	SELECT user_id, account_id, cycle, date_to AS closes_on, created_at FROM invoices
	UNION ALL
	SELECT user_id, account_id, (cycle - interval '1 month')::date, date_from, created_at FROM invoices
) c ORDER BY user_id, account_id, cycle, created_at DESC;

UPDATE accounts a SET due_day = extract(day FROM last.date_to + 7)
FROM (SELECT DISTINCT ON (user_id, account_id) * FROM invoices ORDER BY user_id, account_id, created_at DESC) last
WHERE last.user_id = a.user_id AND last.account_id = a.id;

UPDATE transactions t SET cycle = i.cycle
FROM import_entries e JOIN invoices i ON i.user_id = e.user_id AND i.id = e.import_id
WHERE e.user_id = t.user_id AND e.transaction_id = t.id;

-- Each instalment to come goes to its own invoice, and not before that invoice opens. The
-- first one decides by its date, unless the bank did.
UPDATE transactions t SET cycle = place.cycle, date = greatest(t.date, place.opens)
FROM (
	SELECT x.user_id, x.id, x.cycle,
		coalesce(c.closes_on, (x.before + (least(a.due_day, extract(day FROM x.before + interval '1 month' - interval '1 day')::int) - 1)) - 7) AS opens
	FROM (
		SELECT t.user_id, t.account_id, t.id, (b.cycle + make_interval(months => t.installment - b.installment))::date AS cycle,
			(b.cycle + make_interval(months => t.installment - b.installment - 1))::date AS before
		FROM transactions t JOIN (
			SELECT DISTINCT ON (t.user_id, t.plan_id) t.user_id, t.plan_id, t.installment, coalesce(t.cycle,
				(date_trunc('month', t.date + 7) + CASE WHEN extract(day FROM t.date + 7) >=
					least(a.due_day, extract(day FROM date_trunc('month', t.date + 7) + interval '1 month' - interval '1 day'))
					THEN interval '1 month' ELSE interval '0' END)::date) AS cycle
			FROM transactions t JOIN accounts a ON a.user_id = t.user_id AND a.id = t.account_id
			WHERE t.plan_id IS NOT NULL AND a.due_day IS NOT NULL
			ORDER BY t.user_id, t.plan_id, t.cycle IS NULL, t.installment
		) b ON b.user_id = t.user_id AND b.plan_id = t.plan_id
		WHERE t.expected AND t.cycle IS NULL
	) x
	JOIN accounts a ON a.user_id = x.user_id AND a.id = x.account_id
	LEFT JOIN closings c ON c.user_id = x.user_id AND c.account_id = x.account_id AND c.cycle = x.before
) place
WHERE place.user_id = t.user_id AND place.id = t.id;
