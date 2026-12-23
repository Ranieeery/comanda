---
paths:
  - "test/**"
  - "**/*_test.go"
  - "web/e2e/**"
  - "web/playwright.config.ts"
  - "web/src/**/*.test.ts"
---

# Tests

- Names and comments say the behaviour that a person would notice, not the function.
- Integration tests have a database each, and run in parallel. They create users through the store and everything else through the API.
- The browser tests have three projects, in this order: `flows` builds the data, one after the other; `screens` only reads it, in two themes and three widths, with axe; `control` runs last, because it deletes the user.
- Only one run at a time: they share the compose project `comanda-e2e` and its ports. Heavy work at the same time makes them slow and unstable.
- Use the whole Chromium (`channel: 'chromium'`). The reduced one has no notifications.
- After reloading, the screen first shows what the device had. Wait for the new value before reading a number.
- Take out a simulated route with `unrouteAll({ behavior: 'wait' })`: one more try may be on its way.
- No test talks to an outside service. Push services, Google and the fingerprint have stand-ins.
