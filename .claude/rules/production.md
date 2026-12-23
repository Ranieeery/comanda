---
paths:
  - ".github/**"
  - "deploy/**"
  - "Dockerfile"
  - "compose.yaml"
  - "docs/DEPLOY.md"
---

# Production

- The pipeline publishes `main` when every job passes. The image is built at the same time as the tests, and only used after them.
- Order: migrations, then the service, then the jobs. The previous version keeps answering if the new one does not start.
- A new job has to exist, with its permissions, before the pipeline updates it.
- It has to stay in the free plans: at most one instance, nothing that keeps the database awake, few versions of secrets.
- Third-party actions are pinned by commit. Permissions are the smallest, and there is no `pull_request_target`.
- The backup test makes and restores a real one. Keep it passing when a role or a table changes.
- Touch only the resources named in `docs/DEPLOY.md`. The accounts may have other projects.
