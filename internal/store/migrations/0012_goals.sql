-- What the user is saving for. The money only moves when the user says so.
CREATE TABLE goals (
	id           uuid NOT NULL, -- chosen by the device, so that sending twice creates one
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
	icon         text NOT NULL CHECK (icon ~ '^[a-z]{1,20}$'),
	target_cents bigint NOT NULL CHECK (target_cents BETWEEN 1 AND 100000000000),
	due          date CHECK (extract(day FROM due) = 1), -- a month of the calendar, not a cycle
	start_cents  bigint NOT NULL DEFAULT 0 CHECK (start_cents BETWEEN 0 AND 100000000000), -- saved before using the app
	ended        boolean NOT NULL DEFAULT false, -- deleted, but it still explains what it paid
	created_at   timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id)
);

-- What the user put in a goal, or took back when negative. Each confirmation has one ID.
CREATE TABLE goal_moves (
	id           uuid NOT NULL,
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
	goal_id      uuid NOT NULL,
	date         date NOT NULL CHECK (date BETWEEN '2000-01-01' AND '2099-12-31'),
	amount_cents bigint NOT NULL CHECK (amount_cents <> 0 AND abs(amount_cents) <= 100000000000),
	created_at   timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (user_id, id, goal_id),
	FOREIGN KEY (user_id, goal_id) REFERENCES goals ON DELETE CASCADE
);
CREATE INDEX ON goal_moves (user_id, goal_id);

ALTER TABLE goals ENABLE ROW LEVEL SECURITY;
ALTER TABLE goal_moves ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON goals TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON goal_moves TO comanda_app USING (user_id = app_user_id());
GRANT SELECT, INSERT, DELETE ON goals, goal_moves TO comanda_app;
GRANT UPDATE (name, icon, target_cents, due, start_cents, ended) ON goals TO comanda_app;

-- The goal whose money pays it. A purchase in instalments has it once, for all of them.
ALTER TABLE transactions ADD goal_id uuid, ADD FOREIGN KEY (user_id, goal_id) REFERENCES goals;
ALTER TABLE plans ADD goal_id uuid, ADD FOREIGN KEY (user_id, goal_id) REFERENCES goals;
CREATE INDEX ON transactions (user_id, goal_id);
CREATE INDEX ON plans (user_id, goal_id);
GRANT UPDATE (goal_id) ON transactions, plans TO comanda_app;

-- The last cycle whose result the user already decided about.
ALTER TABLE users ADD goals_seen date CHECK (extract(day FROM goals_seen) = 1);
GRANT UPDATE (goals_seen) ON users TO comanda_app;
