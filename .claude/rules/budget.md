---
paths:
  - "internal/budget/**"
  - "internal/store/{cycles,plans,people,fixed,ledger}.go"
  - "web/src/lib/{cycle,pending,shares,summary,invoices,check}.ts"
---

# Cycle and money

The rules are in `docs/PRODUCT.md`. These are the ones easy to break:

- A cycle is named after the month in which its invoice falls due: `2027-01` goes from November to December. A purchase on the closing day is already in the next one.
- The invoice chosen by the bank wins over the date of the purchase.
- "Posso gastar" uses only the part of the user. The invoice and the limit use whole amounts, because the user pays the bank.
- Transfers and repayments are neither spending nor income. A repayment on the card pays the invoice.
- A planned fixed expense counts until the real one is recorded, and then the real amount takes its place.
- Nothing computed is stored: correcting an old purchase corrects every number.
- Leftover cents go to the first instalment, and the parts always add up to the total.
- The app repeats some of this to count what waits for a connection (`pending.ts`). A change on one side changes the other.
