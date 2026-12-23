import type { Transaction } from '../api/client'
import { dayName, shiftDay } from './dates'
import { money } from './money'

type Around = { before: Transaction[]; here: Transaction[]; after: Transaction[]; from: string; closes: string }

const near = 4 // days around a closing in which the bank may choose the other invoice
const max = 3
const charged = (t: Transaction) => t.kind === 'expense' || t.kind === 'refund'
const apart = (a: Transaction, b: Transaction) => Math.abs(Date.parse(a.date) - Date.parse(b.date)) / 86_400_000
const total = (all: Transaction[]) => -all.reduce((sum, t) => sum + t.amount_cents, 0)

/** What may explain why the invoice of the bank is not the one of the app, the likeliest first.
 * `missing` is the total of the bank minus the one of the app. All the transactions are of the card. */
export function explainGap(missing: number, { before, here, after, from, closes }: Around, now: string): string[] {
  if (!missing) return []
  const found: string[] = []
  const inThis = here.filter(charged)
  const tell = (t: Transaction) => `${t.description}, de ${dayName(t.date, now)}`

  // The whole day of a closing may be in the other invoice.
  const next = after.filter((t) => charged(t) && t.date === closes)
  if (next.length > 1 && total(next) === missing) found.push(`As compras de ${dayName(closes, now)} somam essa diferença e estão na fatura seguinte. O banco pode ter posto nesta.`)
  const first = inThis.filter((t) => t.date === from)
  if (first.length > 1 && total(first) === -missing) found.push(`As compras de ${dayName(from, now)} somam essa diferença. O banco pode ter posto na fatura anterior.`)

  const expected = inThis.filter((t) => t.expected)
  if (expected.length > 1 && total(expected) === -missing) found.push('As parcelas previstas somam essa diferença. O banco pode não ter cobrado nenhuma delas.')

  // The same purchase twice is likelier than one that the bank does not have.
  const same = inThis.filter((t) => -t.amount_cents === -missing)
  const twice = same.find((t, i) => same.slice(i + 1).some((o) => apart(o, t) <= near))
  if (twice) {
    const other = same.slice(same.indexOf(twice) + 1).find((o) => apart(o, twice) <= near)!
    found.push(`Há dois lançamentos desse valor: ${tell(twice)}, e ${tell(other)}. Um deles pode ser repetido.`)
  }
  else for (const t of same) found.push(`${tell(t)}, tem esse valor. Pode não estar na fatura do banco${t.expected ? ', porque ainda é só uma previsão' : ''}.`)

  const fits = (t: Transaction) => charged(t) && -t.amount_cents === missing
  for (const t of after) if (fits(t) && t.date <= shiftDay(closes, near)) found.push(`${tell(t)}, tem esse valor e está na fatura seguinte.`)
  for (const t of before) if (fits(t) && t.date >= shiftDay(from, -near)) found.push(`${tell(t)}, tem esse valor e está na fatura anterior.`)

  // Something with the wrong sign counts twice.
  const wrong = inThis.find((t) => -2 * t.amount_cents === -missing)
  if (wrong) found.push(`${tell(wrong)}, de ${money(Math.abs(wrong.amount_cents))}, pode estar com o sinal trocado: gasto no lugar de estorno, ou o contrário.`)
  return [...new Set(found)].slice(0, max)
}
