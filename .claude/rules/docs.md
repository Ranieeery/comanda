---
paths:
  - "docs/**"
  - "README*.md"
  - "AGENTS.md"
  - ".claude/**/*.md"
---

# Documents

- One fact lives in one file, and the others point to it: rules in `PRODUCT.md`, looks and tone in `DESIGN.md`, how in `ARCHITECTURE.md`, why in `DECISIONS.md`, production in `DEPLOY.md`, what is open in `ROADMAP.md`.
- They describe how it is now. History stays in Git.
- Plain Brazilian Portuguese, short sentences, for a reader who does not know the code. The two READMEs change together.
- A decision has a number, what was discarded and the reason. The next one gets the next number.
- `AGENTS.md` and `.claude/` are in English. A rule goes there when an agent got it wrong, or would, and the code does not show it. Remove the ones that stopped being true.
- Everything here is public.
