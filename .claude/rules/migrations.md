---
paths:
  - "internal/store/migrations/**"
  - "internal/store/migrate.go"
---

# Migrations

- Never edit one that is in `main`. Add the next number.
- The migration runs before the new version, while the previous one still answers. Only add: columns with a default or nullable, new tables, new functions. Removing or renaming waits for a later release.
- A function that the app calls may gain columns at the end, because the app asks for them by name.
- Every table with user data has `user_id` in its key and in its foreign keys, `ENABLE ROW LEVEL SECURITY`, the `own_rows` policy and the smallest `GRANT`, by column for `UPDATE`. PostgreSQL checks foreign keys without applying the policies.
- A function that passes the barrier (`SECURITY DEFINER`) sets `search_path`, revokes from `PUBLIC`, returns only what is needed, and is listed in `docs/ARCHITECTURE.md`.
- Months are a `date` with a check for the first day. A domain does not work with pgx here.
- A new table goes in the export, or in the list of exceptions of `TestEveryTableIsExported` with a reason.
- Before publishing one, make a backup: skill `publish`.
