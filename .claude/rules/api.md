---
paths:
  - "api/**"
  - "internal/server/**"
  - "web/src/api/**"
---

# API

- Change `api/openapi.yaml` first, then run `npm run api` in `web`. Never edit `schema.d.ts`.
- The integration tests compare every answer with the contract. In YAML flow mappings, quote descriptions that have commas.
- Creating is safe to repeat: the device chooses the ID, and the same ID does not duplicate or undo a later edit. An ID that was deleted answers 410.
- Validation says what is wrong with each field, by its name (`invalid`).
- A route uses `signedIn`, unless a locked app needs it (`evenLocked`). What exports or deletes everything also uses `recently`.
- An address that comes from outside and that the server will call has to be in a list of known hosts.
