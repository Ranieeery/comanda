#!/usr/bin/env bash
# Makes a backup of a database with two users and restores it from the bucket into an empty one.
set -euo pipefail
cd "$(dirname "$0")/../.."
export MSYS_NO_PATHCONV=1 # Git Bash on Windows
id=comanda-backup-test
login=key:secretsecret # of the throwaway bucket
work=$(mktemp -d)
clean() {
	docker rm -fv $id-db $id-s3 $id-check >/dev/null 2>&1 || true
	docker network rm $id >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap clean EXIT
clean && mkdir -p "$work"

docker build -q -t $id-app . >/dev/null &
docker build -q -t $id deploy/backup >/dev/null &
wait -n && wait -n
docker network create $id >/dev/null
docker run -d --name $id-db --network $id -e POSTGRES_PASSWORD=test postgres:18-alpine >/dev/null
docker run -d --name $id-s3 --network $id -e RUSTFS_ACCESS_KEY=key -e RUSTFS_SECRET_KEY=secretsecret rustfs/rustfs >/dev/null
sql() { docker exec -i $id-db psql -h 127.0.0.1 -U postgres -XAtq -v ON_ERROR_STOP=1 "$@"; }
for _ in $(seq 60); do sql -c 'SELECT 1' >/dev/null 2>&1 && break || sleep 0.5; done

s3() { docker run --rm --network $id --entrypoint curl $id -sf --user "$login" --aws-sigv4 aws:amz:auto:s3 "$@"; }
for _ in $(seq 60); do s3 -X PUT "http://$id-s3:9000/backups" >/dev/null && break || sleep 0.5; done

sql <<'SQL'
CREATE ROLE comanda_owner LOGIN PASSWORD 'test' CREATEROLE BYPASSRLS;
CREATE ROLE comanda_app LOGIN PASSWORD 'test';
CREATE DATABASE comanda OWNER comanda_owner;
CREATE DATABASE restored OWNER comanda_owner;
SQL
docker run --rm --network $id -e MIGRATION_DATABASE_URL="postgres://comanda_owner:test@$id-db/comanda?sslmode=disable" $id-app migrate >/dev/null 2>&1
sql -d comanda <deploy/backup/role.sql
sql -d comanda -c "ALTER ROLE comanda_backup PASSWORD 'test'" -c "SELECT auth_sign_in('test', name, name) FROM unnest(ARRAY['ana', 'bia']) name" >/dev/null
sql -d comanda <<'SQL'
CREATE ROLE neon_superuser;
CREATE ROLE neon_internal;
ALTER DEFAULT PRIVILEGES FOR ROLE neon_internal IN SCHEMA public GRANT ALL ON TABLES TO neon_superuser;
INSERT INTO accounts (user_id, kind, name) SELECT id, 'checking', 'Conta' FROM users;
INSERT INTO transactions (id, user_id, account_id, date, amount_cents, description)
SELECT uuidv7(), user_id, id, '2026-12-01', -n, 'Açaí ' || n FROM accounts, generate_series(1, 500) n;
SQL

backup() {
	docker run --rm --network $id -e DATABASE_URL="postgres://$1:test@$id-db/comanda" -e AGE_RECIPIENT="$recipient" \
		-e S3_BUCKET_URL="http://$id-s3:9000/backups" -e S3_KEY_ID=key -e S3_SECRET="$2" $id 2>&1
}
docker run --rm --entrypoint age-keygen $id >"$work/key" 2>/dev/null
recipient=$(sed -n 's/^# public key: //p' "$work/key")

if backup comanda_app secretsecret; then echo "FAIL: a role that cannot see everything made a backup" && exit 1; fi
if backup comanda_backup wrong; then echo "FAIL: a refused upload was reported as a success" && exit 1; fi
sent=$(backup comanda_backup secretsecret) && echo "$sent"
name=$(sed -n 's/^sent \([^,]*\),.*/\1/p' <<<"$sent")

s3 "http://$id-s3:9000/backups/$name" >"$work/file"
if grep -aq "Conta\|PGDMP" "$work/file"; then echo "FAIL: the file is readable without the key" && exit 1; fi
# The other place does not have the internal roles of Neon.
sql -d comanda -c 'ALTER DEFAULT PRIVILEGES FOR ROLE neon_internal IN SCHEMA public REVOKE ALL ON TABLES FROM neon_superuser' -c 'DROP ROLE neon_internal, neon_superuser'
here=$(cygpath -m "$work" 2>/dev/null || echo "$work")
docker run --rm --network $id --user root -v "$here/key:/key:ro" -v "$here/file:/file:ro" \
	-e DATABASE_URL="postgres://comanda_owner:test@$id-db/restored" --entrypoint sh $id /restore.sh

state() {
	sql -d "$1" -c "SELECT 'transactions', count(*), sum(amount_cents), md5(string_agg(t::text, '' ORDER BY id)) FROM transactions t" \
		-c "SELECT 'users', count(*), md5(string_agg(t::text, '' ORDER BY id)) FROM users t" \
		-c "SELECT 'categories', count(*) FROM categories" -c "SELECT 'policies', count(*) FROM pg_policies" \
		-c "SELECT 'grants', count(*) FROM information_schema.column_privileges WHERE grantee = 'comanda_app'"
}
state comanda >"$work/before" && state restored >"$work/after"
diff "$work/before" "$work/after" && cat "$work/after"
docker run -d --network $id --name $id-check -e DATABASE_URL="postgres://comanda_app:test@$id-db/restored?sslmode=disable" $id-app >/dev/null
sleep 2 && docker exec $id-check /comanda healthcheck && docker rm -f $id-check >/dev/null
echo "OK: restored, and the app runs on it"
