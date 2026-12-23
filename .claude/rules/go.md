---
paths:
  - "cmd/**/*.go"
  - "internal/**/*.go"
---

# Go

- Use the current standard library first: `uuid`, `new(expr)`, `errors.AsType`, `slices`, `maps`. Check `go.mod` for the version before assuming that something does not exist.
- Dependencies point one way: `server` → `store` → `budget`, `statement`, `date`. `budget` and `statement` never see the database or HTTP.
- Every query on user data runs inside `store.as(ctx, userID, fn)` and also filters by `user_id`. Row-Level Security is the second barrier, not the first.
- Errors the user can cause are named in `store` and turned into a status in `server.answer`. Anything else is a 500 with a log.
- Logs have the route pattern and the status, never the URL, a value, a description, an email or the address of a push device.
- The day comes from the device (`today`), because it knows where the person is. Only the daily job uses the clock, in the time zone of the user.
- Return an empty slice, not `nil`: the contract has arrays, never null.
