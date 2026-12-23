# Decrypts /file with /key and restores it into the empty database of DATABASE_URL, all or
# nothing. The roles comanda_app and the owner must exist. See docs/DEPLOY.md.
set -eu -o pipefail
: "${DATABASE_URL:?}"
age --decrypt --identity /key --output /tmp/dump /file
# Neon adds default privileges for its own internal roles, which do not exist anywhere else.
pg_restore --list /tmp/dump | grep -v 'DEFAULT ACL' >/tmp/list
pg_restore --exit-on-error --single-transaction --no-owner --use-list=/tmp/list --dbname="$DATABASE_URL" /tmp/dump
echo "restored"
