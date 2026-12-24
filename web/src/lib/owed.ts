import type { OwedTab } from '../api/client'

/** The parts of what is owed, so that the person can check that everything is there. */
export function check(items: OwedTab['items']) {
  const sum = (which: (item: OwedTab['items'][number]) => boolean) => items.filter(which).reduce((total, i) => total + i.amount_cents, 0)
  return {
    bought: sum((i) => !i.payment && i.amount_cents > 0),
    refunded: 0 - sum((i) => !i.payment && i.amount_cents < 0),
    paid: 0 - sum((i) => i.payment),
  }
}
