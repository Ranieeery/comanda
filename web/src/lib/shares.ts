import type { Share, Transaction } from '../api/client'

/** Whose a purchase is, as chosen in the form. Without an amount, the person has an equal part. */
export type Split = { mode: 'mine' | 'split' | 'other'; people: { id: string; cents?: number }[] }

export const mine: Split = { mode: 'mine', people: [] }

/** Without who was deleted on another device. Until the list arrives, trust what was chosen. */
export const onlyKnown = (split: Split, people?: { id: string }[]): Split =>
  people ? { ...split, people: split.people.filter((p) => people.some((known) => known.id === p.id)) } : split

const equal = (cents: number, people: number) => Math.floor(cents / (people + 1))

export function sharesOf({ mode, people }: Split, cents: number): Share[] {
  if (mode === 'mine') return []
  if (mode === 'other') return people.slice(0, 1).map((p) => ({ person_id: p.id, amount_cents: cents }))
  // Each person has one part, and the user another, with the cents that are left over.
  return people.map((p) => ({ person_id: p.id, amount_cents: p.cents ?? equal(cents, people.length) }))
}

/** What the form shows for something already recorded. */
export function splitOf(shares: Share[], cents: number): Split {
  if (!shares.length) return mine
  if (shares.length === 1 && shares[0]!.amount_cents === cents) return { mode: 'other', people: [{ id: shares[0]!.person_id }] }
  const same = shares.every((s) => s.amount_cents === equal(cents, shares.length))
  return { mode: 'split', people: shares.map((s) => ({ id: s.person_id, cents: same ? undefined : s.amount_cents })) }
}

/** What is wrong with it, in words. */
export function splitProblem(split: Split, cents: number) {
  if (split.mode === 'mine') return ''
  if (!split.people.length) return 'Escolha de quem é, ou marque como só sua.'
  const shares = sharesOf(split, cents)
  if (shares.some((s) => s.amount_cents < 1)) return 'A parte de cada pessoa precisa ter um valor.'
  return sharedCents(shares) > cents ? 'As partes passam do valor da compra.' : ''
}

export const sharedCents = (shares: Share[]) => shares.reduce((sum, s) => sum + s.amount_cents, 0)

/** The part of the user, with the sign of the transaction. */
export const ownCents = ({ amount_cents, shares }: Pick<Transaction, 'amount_cents' | 'shares'>) =>
  amount_cents - Math.sign(amount_cents) * sharedCents(shares)
