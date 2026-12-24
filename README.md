**English** | [Português](README.pt-BR.md)

# Comanda

Personal finance app that answers one question: **how much can I still spend this month?**

It follows the credit card billing cycle instead of the calendar month, knows when each
installment plan ends, and keeps a tab (a *comanda*) for every person who bought something
on your card.

**Status:** in development. You can record what comes in and goes out, by account and
category, with screens for phone and computer, import Nubank statements, follow instalments,
see how much can still be spent in the cycle and split purchases with other people. It works on
the phone without a connection, and the data can be exported or deleted. See the [roadmap](docs/ROADMAP.md).

## What it will do

- **How much I can spend:** income minus savings, fixed expenses, installments and what was
  already spent in the cycle.
- **Installments:** what is coming, when each plan ends and how much it frees per month.
- **Tabs with other people:** assign all or part of a purchase to someone and track what they
  owe you, installment by installment. Invite them, and they see the same tab in their own app.
- **Goals:** decide, when a cycle ends, what the money you saved is for.
- **Bank import:** Nubank OFX files, card and account, reviewed before anything is saved.
- **Notifications:** the day before something falls due, when someone is late, and when the other
  person of a tab has something to tell.
- **Offline entry:** record a purchase without a connection and sync it later.

## Planned stack

| Layer | Choice |
| --- | --- |
| Back end | Go, a single service |
| Database | PostgreSQL |
| Front end | PWA with React, Vite and TypeScript, embedded in the Go binary |
| Hosting | Cloud Run and Neon, with encrypted backups in Cloudflare R2 |

## Running it

Requires Docker.

```sh
docker compose up -d --build --wait
```

Then open <http://localhost:8090>.

This copy has no password and answers only on your machine. Do not open its port to the
network.

### Login with Google

Optional on your own machine. Copy `.env.example` to `.env`, fill it in as the file explains, and
start the app again. Git ignores `.env`.

## Tests

Requires Go 1.27 and Docker. The integration tests start their own PostgreSQL.

```sh
go test ./...
```

The front end requires Node 26. The browser tests start their own copy of the app, apart from
the one you use:

```sh
cd web
npm ci
npm test
npx playwright install chromium
npm run e2e
```

To work on the screens, keep the app running and use `npm run dev`.

The API is described in [api/openapi.yaml](api/openapi.yaml). After changing that file, run
`npm run api` in `web` to update the front-end types.

## Documentation

The documents are in Portuguese.

- [Product](docs/PRODUCT.md): scope, vocabulary and rules
- [Design](docs/DESIGN.md): looks, screen patterns and tone of the texts
- [Architecture](docs/ARCHITECTURE.md): components, import, offline and security
- [Decisions](docs/DECISIONS.md): what was chosen and why
- [Production](docs/DEPLOY.md): how to publish a version and restore a backup
- [Roadmap](docs/ROADMAP.md): deliveries, open questions and what comes later

## License

[MIT](LICENSE). The software is provided as is, without warranty. If you host it, you are
responsible for the data you store in it.
