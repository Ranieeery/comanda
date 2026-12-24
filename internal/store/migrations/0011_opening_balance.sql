-- What the card still owed when the invoice of the file opened, as the balance of the bank tells.
-- NULL when the file does not say it. It goes away with its import.
ALTER TABLE imports ADD opening_cents bigint CHECK (abs(opening_cents) <= 100000000000);
