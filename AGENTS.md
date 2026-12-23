# AGENTS.md

Guidance for AI coding agents in this repository.

## Project

Comanda answers how much can still be spent before the credit card invoice closes. It is a daily tool of its author, and of a few invited people, not a commercial product. When daily use and portfolio disagree, daily use wins.

One Go service with PostgreSQL, and a React PWA embedded in the binary. The repository is public, and so is everything written in it, including this file.

## Where things are

| Path | What it has |
| --- | --- |
| `api/openapi.yaml` | The contract of the API, written before the code |
| `cmd/comanda` | The commands: `serve`, `notify`, `migrate`, `healthcheck` |
| `internal/budget` | The rules of the cycle, without the database |
| `internal/statement` | Reads and cleans the files of the bank |
| `internal/store` | Every query, and the migrations |
| `internal/server` | HTTP, login, sessions and the daily notifications |
| `internal/passkey`, `internal/push` | WebAuthn and Web Push, with the standard library only |
| `web/src` | The app. `offline` has what works without a connection |
| `test/integration`, `web/e2e` | Tests against a real database, and through a browser |
| `deploy` | The Cloudflare Worker and the backup |

The documents are in Portuguese. Read the one that covers the task, and update it in the same commit:

- `docs/PRODUCT.md`: vocabulary and rules. What the app does.
- `docs/DESIGN.md`: how it looks, the patterns of the screens and the tone of the texts.
- `docs/ARCHITECTURE.md`: how it works, including security and offline.
- `docs/DECISIONS.md`: what was chosen, what was discarded and why. Do not reopen one without new evidence.
- `docs/DEPLOY.md`: production.
- `docs/ROADMAP.md`: what is open, and the open questions about the bank.

Rules that only matter in one area are in `.claude/rules/`, with the paths they apply to. Procedures are in `.claude/skills/`. An agent that does not load them by itself should read the matching file first.

## Commands

```sh
go vet ./... && go test ./internal/...   # fast
go test ./test/integration               # starts its own PostgreSQL, needs Docker
cd web && npx tsc --noEmit && npm test   # fast
cd web && npm run e2e                    # builds the image and runs a separate copy, needs Docker
cd web && npm run api                    # after changing api/openapi.yaml
docker compose up -d --build --wait      # the app in http://localhost:8090
```

## Rules for every change

- **Real financial data never enters the repository**, not even masked or in a commit message. Read a statement where it is, and print only what is needed, masked. Tests use invented data.
- No name, email, phone model or value of a real person in code, tests, documents or commits. No secrets in files, output or chat.
- Code, comments and commits are in English, with Conventional Commits. The interface and the documents are in Brazilian Portuguese.
- Comments say why, or what would surprise. They do not repeat the code.
- Few dependencies. A new one needs a reason that the standard library or a few lines do not cover.
- Money is an integer in cents. Negative goes out.
- Do what was asked. List other things worth doing at the end, and leave them alone.

## Checking the work

- While working, run the tests of what changed. Run everything once at the end, before publishing.
- Check as much as it takes in a migration, in login and isolation between users, in what adds up money, and in a bug that is hard to reproduce.
- Reproduce a bug before explaining it. If it only happens on a phone, look at the phone (skill `diagnose-phone`) instead of guessing.
- A test that fails is a finding. Do not loosen it to pass, and say when the mistake was in the test.
- Reviews by other agents are opinions: verify each finding in the code before acting on it.

## Talking to the author

- In Brazilian Portuguese, short, starting with the result. Say what was not tested.
- Do not stop to wait for something that runs in the background. Continue with the rest, and report when it ends.
- A push to `main` goes to production by itself. Finished and tested work may be published. Anything in production outside the pipeline, such as secrets, schedules, permissions, DNS or the database by hand, needs an explicit yes.
