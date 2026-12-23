---
paths:
  - "internal/statement/**"
  - "internal/store/imports.go"
  - "web/src/screens/ImportScreen.tsx"
  - "**/testdata/**"
---

# Bank statements

- Files in `testdata/` are invented. Never copy, shorten or mask a real one to make a fixture: write it from the format described in `docs/ARCHITECTURE.md`.
- Descriptions may bring names, documents and accounts of other people. `clean.go` takes them out before anything is stored or shown.
- Importing the same file twice changes nothing, and nothing is recorded before the review.
- When a manual entry and the statement disagree, ask, and suggest the statement.
- An import can be undone, including what it taught about the closing of the invoice.
- What is still not known about Nubank is in the open questions of `docs/ROADMAP.md`. Do not state it as a fact.
