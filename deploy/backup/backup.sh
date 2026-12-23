# Dumps the database, encrypts it and only then sends it out. The key that decrypts is not here.
set -eu -o pipefail
# In production the secrets come in one file, because the free quota counts each secret.
if [ -n "${SECRETS_FILE:-}" ]; then . "$SECRETS_FILE"; fi
: "${DATABASE_URL:?}" "${AGE_RECIPIENT:?}" "${S3_BUCKET_URL:?}" "${S3_KEY_ID:?}" "${S3_SECRET:?}"

name="comanda-$(date -u +%Y-%m-%dT%H%M%SZ).dump.age"
file="/tmp/$name"
# pg_dump stops with an error, instead of skipping rows, if the role cannot see every user.
pg_dump --format=custom --no-owner --dbname="$DATABASE_URL" | age --recipient "$AGE_RECIPIENT" --output "$file"

# Read from the standard input so that the secret never shows in the list of processes.
printf 'user = "%s:%s"\n' "$S3_KEY_ID" "$S3_SECRET" |
	curl --config - --fail-with-body --silent --show-error --retry 3 --max-time 120 \
		--aws-sigv4 "aws:amz:auto:s3" --upload-file "$file" "$S3_BUCKET_URL/$name"
echo "sent $name, $(wc -c <"$file") bytes"
