import type { Owed, OwedTab } from '../api/client'
import { money, unknown } from './money'

/** The parts of what is owed, so that the person can check that everything is there. What is
 * hidden stays out, as in what is owed. */
export function check(items: OwedTab['items']) {
  const sum = (which: (cents: number, payment: boolean) => boolean) =>
    items.reduce((total, { amount_cents: cents, payment }) => (cents !== null && which(cents, payment) ? total + cents : total), 0)
  return {
    bought: sum((cents, payment) => !payment && cents > 0),
    refunded: 0 - sum((cents, payment) => !payment && cents < 0),
    paid: 0 - sum((_, payment) => payment),
  }
}

/** With something hidden, what is left of the rest is not a debt of zero, nor a payment in advance. */
export const onlyHidden = (tab: Owed) => tab.hidden && tab.owed_cents <= 0

export const owedMoney = (tab: Owed) => (onlyHidden(tab) ? unknown : money(tab.owed_cents))

/** What the user owes in all the tabs, as far as it shows. */
export function owedTotal(tabs: Owed[]) {
  const cents = tabs.reduce((sum, t) => sum + Math.max(t.owed_cents, 0), 0)
  return cents === 0 && tabs.some((t) => t.hidden) ? unknown : money(cents)
}
