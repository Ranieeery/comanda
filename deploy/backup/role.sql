-- Run once, as the owner of the database, and then set a password. It reads the rows of every
-- user, and cannot write anything.
CREATE ROLE comanda_backup LOGIN BYPASSRLS NOCREATEDB NOCREATEROLE;
GRANT pg_read_all_data TO comanda_backup;
ALTER ROLE comanda_backup SET default_transaction_read_only = on;
