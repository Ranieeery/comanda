# Runs once a day as a Cloud Run job. pg_dump must be as new as the database.
FROM postgres:18-alpine
RUN apk add --no-cache age curl
COPY backup.sh restore.sh /
USER postgres
ENTRYPOINT ["sh", "/backup.sh"]
