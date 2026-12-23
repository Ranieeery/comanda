---
paths:
  - "web/src/**/*.tsx"
  - "web/src/styles.css"
  - "web/index.html"
---

# Interface

- The reference is a fintech app: one number that dominates, little text, neutral screen. The paper of the tab is the only bold element.
- To look at another month, category or item, change the data in the same screen. Dialogs are for forms and confirmations.
- What looks like data can be touched and leads to its details.
- Phone first, and a layout of its own from 960 px. It has to fit in 320 px.
- React, TanStack Query and plain CSS, with the variables of `styles.css`. No library of components, routes, forms or icons.
- The Content Security Policy only allows files of the same origin: no inline script, no external font or image.
- Texts in Brazilian Portuguese, short and direct. Do not assume the gender of anyone: "Comanda de Ana", never "da Ana".
- Errors say what happened and what to do. Do not say that something was saved when it waits in the device.
- An element that says something by colour also says it in text. Hover does not exist on a phone, and stays stuck after a touch.
