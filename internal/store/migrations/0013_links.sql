-- A tab that the person also sees in their own account. The owner of the tab invites, and only who
-- has the code can accept. Each side keeps seeing nothing else of the other.
CREATE TABLE links (
	user_id       uuid NOT NULL REFERENCES users ON DELETE CASCADE, -- the owner of the tab
	person_id     uuid NOT NULL,
	id            uuid NOT NULL DEFAULT uuidv7() UNIQUE, -- how the friend asks for it
	owner_name    text NOT NULL, -- what each one shows to the other: the name of the account
	code          text NOT NULL UNIQUE CHECK (code ~ '^[0-9A-Z]{8}$'),
	code_until    timestamptz NOT NULL,
	friend_id     uuid REFERENCES users ON DELETE CASCADE, -- NULL while it is only an invitation
	friend_name   text,
	seen_at       timestamptz, -- when the friend last looked at it
	claim_id      uuid,        -- a payment that the friend says was made, and the owner did not confirm yet
	claim_cents   bigint CHECK (claim_cents BETWEEN 1 AND 100000000000),
	claim_date    date CHECK (claim_date BETWEEN '2000-01-01' AND '2099-12-31'),
	claim_refused boolean NOT NULL DEFAULT false,
	settled_id    uuid, -- the last one confirmed, so that sending it again changes nothing
	settled_at    timestamptz,
	PRIMARY KEY (user_id, person_id),
	FOREIGN KEY (user_id, person_id) REFERENCES people ON DELETE CASCADE,
	UNIQUE (user_id, friend_id),
	UNIQUE (friend_id, id),
	CHECK (friend_id <> user_id),
	CHECK ((friend_id IS NULL) = (friend_name IS NULL)),
	CHECK ((claim_id IS NULL) = (claim_cents IS NULL) AND (claim_id IS NULL) = (claim_date IS NULL)),
	CHECK (claim_id IS NULL OR friend_id IS NOT NULL)
);

-- From which day on the friend counts the tab in what can still be spent. Changing it does not
-- touch the cycles that ended.
CREATE TABLE link_counting (
	user_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE, -- the friend
	link_id  uuid NOT NULL,
	from_day date NOT NULL,
	counts   boolean NOT NULL,
	PRIMARY KEY (user_id, link_id, from_day),
	FOREIGN KEY (user_id, link_id) REFERENCES links (friend_id, id) ON DELETE CASCADE
);

-- What already counted when a link ended. Without it, the past cycles of the friend would change.
CREATE TABLE kept_debts (
	id           uuid NOT NULL DEFAULT uuidv7(),
	user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE, -- the friend
	owner_id     uuid NOT NULL, -- whose tab it was, who may no longer exist
	date         date NOT NULL,
	amount_cents bigint NOT NULL,
	PRIMARY KEY (user_id, id)
);

ALTER TABLE links ENABLE ROW LEVEL SECURITY;
ALTER TABLE link_counting ENABLE ROW LEVEL SECURITY;
ALTER TABLE kept_debts ENABLE ROW LEVEL SECURITY;
CREATE POLICY own_rows ON links TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON link_counting TO comanda_app USING (user_id = app_user_id());
CREATE POLICY own_rows ON kept_debts TO comanda_app USING (user_id = app_user_id());
-- The friend also reaches the link, but never creates one: that would open the tab of anyone.
CREATE POLICY friend_reads ON links FOR SELECT TO comanda_app USING (friend_id = app_user_id());
CREATE POLICY friend_changes ON links FOR UPDATE TO comanda_app USING (friend_id = app_user_id());
CREATE POLICY friend_leaves ON links FOR DELETE TO comanda_app USING (friend_id = app_user_id());

-- Who the friend is has no grant, so only accept_invitation decides it.
GRANT SELECT, DELETE ON links TO comanda_app;
GRANT INSERT (user_id, person_id, owner_name, code, code_until) ON links TO comanda_app;
GRANT UPDATE (code, code_until, seen_at, claim_id, claim_cents, claim_date, claim_refused, settled_id, settled_at) ON links TO comanda_app;
GRANT SELECT, INSERT, DELETE ON link_counting TO comanda_app;
GRANT SELECT, DELETE ON kept_debts TO comanda_app;

-- When something entered a tab, to tell the friend what is new.
ALTER TABLE shares ADD added_at timestamptz NOT NULL DEFAULT now();
GRANT UPDATE (amount_cents) ON shares TO comanda_app;

-- What the friends count. It has no grant: only the functions below read it.
CREATE VIEW counted_debts AS
	SELECT l.id AS link_id, l.user_id AS owner_id, l.friend_id, t.date,
		CASE WHEN t.amount_cents < 0 THEN s.amount_cents ELSE -s.amount_cents END AS amount_cents
	FROM links l
	JOIN shares s ON s.user_id = l.user_id AND s.person_id = l.person_id
	JOIN transactions t ON t.user_id = s.user_id AND t.id = s.transaction_id
	WHERE (SELECT c.counts FROM link_counting c WHERE c.user_id = l.friend_id AND c.link_id = l.id AND c.from_day <= t.date
		ORDER BY c.from_day DESC LIMIT 1);
REVOKE ALL ON counted_debts FROM PUBLIC;

-- The three functions below pass the barrier between two people, and each one gives only this.

-- Who invites, for somebody that has the code.
CREATE FUNCTION invitation(p_code text) RETURNS TABLE (owner_name text, own boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp
AS $$
	SELECT l.owner_name, l.user_id = app_user_id() FROM links l
	WHERE app_user_id() IS NOT NULL AND l.code = p_code AND (l.friend_id = app_user_id() OR (l.friend_id IS NULL AND l.code_until > now()))
$$;

-- Accepting twice gives the same link, because the first answer may have been lost.
CREATE FUNCTION accept_invitation(p_code text) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
	UPDATE links l SET friend_id = u.id, friend_name = u.name, seen_at = coalesce(l.seen_at, now())
	FROM users u
	WHERE u.id = app_user_id() AND l.code = p_code AND l.user_id <> u.id
		AND (l.friend_id = u.id OR (l.friend_id IS NULL AND l.code_until > now()))
	RETURNING l.id
$$;

-- The days and the amounts that the user counts from the tabs of other people.
CREATE FUNCTION linked_debts(p_from date) RETURNS TABLE (date date, amount_cents bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp
AS $$ SELECT d.date, d.amount_cents FROM counted_debts d WHERE d.friend_id = app_user_id() AND d.date >= p_from $$;

-- Copies to the friend what already counted, before the link ends or its tab is cleared. Either side
-- can end it. If the link stays, it goes on counting from tomorrow.
CREATE FUNCTION keep_debts(p_link uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
DECLARE
	friend uuid;
	today date;
	counting boolean;
BEGIN
	SELECT l.friend_id, (now() AT TIME ZONE u.timezone)::date INTO friend, today
	FROM links l JOIN users u ON u.id = l.friend_id
	WHERE l.id = p_link AND app_user_id() IN (l.user_id, l.friend_id) FOR UPDATE OF l;
	IF friend IS NULL THEN
		RETURN;
	END IF;
	INSERT INTO kept_debts (user_id, owner_id, date, amount_cents)
	SELECT d.friend_id, d.owner_id, d.date, sum(d.amount_cents) FROM counted_debts d
	WHERE d.link_id = p_link AND d.date <= today GROUP BY 1, 2, 3 HAVING sum(d.amount_cents) <> 0;

	SELECT c.counts INTO counting FROM link_counting c WHERE c.user_id = friend AND c.link_id = p_link ORDER BY c.from_day DESC LIMIT 1;
	DELETE FROM link_counting WHERE user_id = friend AND link_id = p_link;
	IF counting THEN
		INSERT INTO link_counting (user_id, link_id, from_day, counts) VALUES (friend, p_link, today + 1, true);
	END IF;
END $$;

REVOKE ALL ON FUNCTION invitation, accept_invitation, linked_debts, keep_debts FROM PUBLIC;
GRANT EXECUTE ON FUNCTION invitation, accept_invitation, linked_debts, keep_debts TO comanda_app;
