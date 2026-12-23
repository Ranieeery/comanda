---
paths:
  - "internal/server/{auth,google,control,lock,push,notify,proxy}.go"
  - "internal/store/{users,locks,push}.go"
  - "internal/passkey/**"
  - "internal/push/**"
  - "test/integration/{auth,google,control,lock,push,isolation}_test.go"
---

# Login, lock and notifications

- The email is never stored. A session keeps a keyed hash of it, so that leaving the list ends the access.
- The local login has no password. It must keep refusing public addresses, other hosts and Cloud Run.
- The lock is enforced by the service, not by hiding the screen. While locked there is no signing out, and signing in again in the same browser keeps it: Google may not ask for a password.
- Every key of the lock uses a new random user ID. With the same one, a second device would replace the key of the first and lock it out.
- A challenge works once. A device of notifications belongs to a session and ends with it.
- Notifications say what and who, never how much, because the lock screen shows them.
- Test isolation both through the API and with the filter missing (`seesOnlyOwnRows`).
- `passkey` and `push` follow the standards with their own code. Keep the official examples in the tests, and ask for a review of any change.
