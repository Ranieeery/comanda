---
paths:
  - "web/src/**/*.tsx"
  - "web/src/styles.css"
  - "web/index.html"
---

# Interface

`docs/DESIGN.md` says how it looks, which pattern to use and how to write. Read it before creating or changing a screen. Here is what the code needs:

- React, TanStack Query and plain CSS, with the variables of `styles.css`. No library of components, routes, forms or icons. No colour outside the variables.
- The Content Security Policy only allows files of the same origin: no inline script, no external font or image.
- Phone first, and a layout of its own from 960 px. It has to fit in 320 px.
- Do not say that something was saved when it waits in the device.
- Hover stays stuck after a touch: it must not change what a selected element looks like.
- A new screen or state goes in `web/e2e/screens.spec.ts`, which checks accessibility, widths and themes. Look at the screenshots.
