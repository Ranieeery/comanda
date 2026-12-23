---
name: publish
description: Publish finished work of Comanda to production and check it. Use when a change is ready to go live, or when a deploy failed.
---

# Publish

1. **Check everything once:** `go vet ./...`, `go test ./...`, and in `web` `npx tsc --noEmit`, `npm test` and `npm run e2e`. Look at the screenshots in `web/test-results` when a screen changed.
2. **Documents:** the change is in `docs/` (see `.claude/rules/docs.md`).
3. **Commit:** Conventional Commits, in English, saying why.
4. **Secrets:** run gitleaks on the history, as the `secrets` job of `.github/workflows/ci.yml` does. The repository is public.
5. **With a migration:** make a backup first, and only continue if it succeeded:
   `gcloud run jobs execute comanda-backup --project comanda-518601 --region southamerica-east1 --wait`
6. **Push to `main`.** The pipeline tests, migrates and publishes. Follow it in the background and continue with other work.
7. **Confirm:** the new version answers in the public address, `GET /api/me` without a session gives 401, and there are no new errors in the logs. Look only at routes and status, never at what people recorded.
8. **If a job fails,** the previous version is still live. Read the log of the job before changing anything. To go back to a version, see `docs/DEPLOY.md`.

Tell the author what is live, what they have to do, and what was not tested on a real device.
