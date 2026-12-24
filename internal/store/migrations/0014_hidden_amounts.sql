-- Who owes may prefer to know how much only when the invoice closes.
ALTER TABLE links
	ADD hides boolean, -- NULL until the friend is asked
	ADD shown_at timestamptz, -- when the owner last told how much it was, before the closing
	ADD shown_on date, -- the day of that where the owner was
	ADD CHECK ((shown_at IS NULL) = (shown_on IS NULL));
GRANT UPDATE (hides, shown_at, shown_on) ON links TO comanda_app;
