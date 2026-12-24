import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { Cycle } from '../api/client'
import { withPending } from '../lib/pending'
import { deliver, discard, flush, hold, keep, type Pending, prune, redeliver, settled } from './outbox'

// The app calls addresses of its own origin, which only exist in a browser.
vi.hoisted(() => {
  const Native = globalThis.Request
  globalThis.Request = class extends Native {
    constructor(input: RequestInfo | URL, init?: RequestInit) {
      super(typeof input === 'string' ? new URL(input, 'http://localhost') : input, init)
    }
  }
})

const calls: string[] = []
let answers: Record<string, number> = {}
let during: Record<string, () => unknown> = {} // what the person does while a call is on its way

beforeEach(() => {
  const saved = new Map<string, string>()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => saved.get(key) ?? null,
    setItem: (key: string, value: string) => saved.set(key, value),
    removeItem: (key: string) => saved.delete(key),
  })
  calls.length = 0
  answers = {}
  during = {}
  vi.stubGlobal('fetch', async (request: Request) => {
    const path = new URL(request.url).pathname
    const body = request.method === 'POST' ? ((await request.json()) as { id: string }).id : path.split('/').at(-1)
    const call = `${request.method} ${body}`
    calls.push(call)
    await during[call]?.()
    const status = answers[call] ?? (request.method === 'POST' ? 201 : 204)
    if (status === 0) throw new TypeError('no network')
    return new Response(status === 204 ? null : '{}', { status, headers: { 'Content-Type': 'application/json' } })
  })
})

const entry = (id: string, more: Partial<Pending> = {}) =>
  ({ kind: 'transaction', user: 'ana', removes: [], body: { id, account_id: 'card', date: '2026-12-22', amount_cents: -1000, kind: 'expense', description: 'Loja' }, ...more }) as Pending
const waiting = () => (JSON.parse(localStorage.getItem('comanda.outbox') ?? '[]') as { body?: { id: string }; refused?: boolean; sent?: number }[]).filter((e) => !e.sent).map((e) => `${e.body?.id ?? 'none'}${e.refused ? ' refused' : ''}`)

describe('outbox', () => {
  it('sends in order, once, and only what is of the user', async () => {
    keep(entry('1'))
    keep(entry('2', { user: 'bia' }))
    keep(entry('3'))
    expect(await flush('ana')).toBe(2)
    expect(calls).toEqual(['POST 1', 'POST 3'])
    expect(waiting()).toEqual(['2'])
  })
  it('stops without a connection, and goes on later', async () => {
    keep(entry('1'))
    keep(entry('2'))
    answers = { 'POST 1': 0 }
    expect(await flush('ana')).toBe(0)
    expect(calls).toEqual(['POST 1'])
    answers = { 'POST 1': 503 }
    expect(await flush('ana')).toBe(0)
    answers = {}
    expect(await flush('ana')).toBe(2)
    expect(waiting()).toEqual([])
  })
  it('waits for the login of the same user', async () => {
    keep(entry('1'))
    answers = { 'POST 1': 401 }
    await expect(flush('ana')).rejects.toMatchObject({ status: 401 })
    expect(waiting()).toEqual(['1'])
  })
  it('does not bring back what was deleted on another device', async () => {
    keep(entry('1'))
    answers = { 'POST 1': 410 }
    expect(await flush('ana')).toBe(1)
    expect(waiting()).toEqual([])
  })
  it('keeps what the service refuses, for the person to correct', async () => {
    keep(entry('1'))
    keep(entry('2'))
    answers = { 'POST 1': 422 }
    expect(await flush('ana')).toBe(1)
    expect(waiting()).toEqual(['1 refused'])
    await flush('ana')
    expect(calls).toEqual(['POST 1', 'POST 2'])
  })
  it('removes the version before, which may have arrived', async () => {
    const first = entry('1')
    keep(first)
    keep(entry('2', { removes: [{ kind: 'transaction', id: '1' }] }), first)
    answers = { 'DELETE 1': 404 }
    await flush('ana')
    expect(calls).toEqual(['DELETE 1', 'POST 2'])
  })
  it('discards also in the service', async () => {
    keep(entry('1'))
    discard(entry('1'))
    await flush('ana')
    expect(calls).toEqual(['DELETE 1'])
    expect(waiting()).toEqual([])
  })
  it('does not send what is being corrected', async () => {
    keep(entry('1'))
    hold('1')
    await flush('ana')
    hold()
    expect(calls).toEqual([])
  })
  it('notices what was corrected or given up while the ones before were going', async () => {
    const [second, third] = [entry('2'), entry('3')]
    keep(entry('1'))
    keep(second)
    keep(third)
    during['POST 1'] = () => {
      discard(second)
      keep(entry('3b', { removes: [{ kind: 'transaction', id: '3' }] }), third)
    }
    await flush('ana')
    await flush('ana')
    expect(calls).toEqual(['POST 1', 'DELETE 2', 'DELETE 3', 'POST 3b'])
    expect(waiting()).toEqual([])
  })
  it('removes what was given up while it was going', async () => {
    keep(entry('1'))
    during['POST 1'] = () => discard(entry('1'))
    await flush('ana')
    await flush('ana')
    expect(calls).toEqual(['POST 1', 'DELETE 1'])
    expect(waiting()).toEqual([])
  })
  it('sends a correction only after the version that was going', async () => {
    keep(entry('1'))
    let corrected: Promise<void> | undefined
    during['POST 1'] = () => {
      corrected = redeliver(entry('2', { removes: [{ kind: 'transaction', id: '1' }] })).then(() => settled(entry('1')))
      return new Promise((resolve) => setTimeout(resolve, 20))
    }
    await flush('ana')
    await corrected
    expect(calls).toEqual(['POST 1', 'DELETE 1', 'POST 2'])
    expect(waiting()).toEqual([])
  })
  it('stays in the numbers until they are read again', async () => {
    keep(entry('1'))
    await flush('ana')
    const stored = () => JSON.parse(localStorage.getItem('comanda.outbox')!) as unknown[]
    prune(Date.now() - 1000)
    expect(stored()).toHaveLength(1)
    prune(Date.now() + 1000)
    expect(stored()).toHaveLength(0)
  })
  it('sends purchases in instalments to their own place', async () => {
    await deliver({ kind: 'plan', body: { id: '9', account_id: 'card', date: '2026-12-22', total_cents: -300, count: 3, current: 1, description: 'Fone' }, removes: [{ kind: 'plan', id: '8' }] })
    expect(calls).toEqual(['DELETE 8', 'POST 9'])
  })
})

describe('the cycle with what is waiting', () => {
  const cycle = {
    from: '2026-11-24', to: '2026-12-24', closes: '2026-12-25', left_cents: 100_000, plan: { income_cents: 1, save_cents: 0 },
    totals: { fixed_cents: 5000, installments_cents: 0, occasional_cents: 0, received_cents: 0 },
    fixed: [{ id: 'gym', amount_cents: 5000, paid_cents: null }],
    cards: [{ account_id: 'card', closes: '2026-12-25', invoice_cents: 0, limit_cents: 500_000, free_cents: 500_000, closed_cents: 0, future_cents: 0 }],
  } as unknown as Cycle
  const body = entry('1').body
  const plan = { kind: 'plan' as const, removes: [], body: { id: '2', account_id: 'card', date: '2026-12-22', total_cents: -10_000, count: 3, current: 1, description: 'Fone', shares: [{ person_id: 'p', amount_cents: 5000 }] } }

  it('counts the part of the user, and takes the whole from the limit', () => {
    const got = withPending(cycle, [entry('1', { body: { ...body, shares: [{ person_id: 'p', amount_cents: 400 }] } as Pending['body'] } as Partial<Pending>), plan])
    expect(got.left_cents).toBe(100_000 - 600 - 1667)
    expect(got.totals).toMatchObject({ occasional_cents: 600, installments_cents: 1667 })
    expect(got.cards[0]).toMatchObject({ invoice_cents: 1000 + 3334, future_cents: 6666, free_cents: 500_000 - 11_000 })
  })
  it('puts the real amount in the place of the planned one', () => {
    const got = withPending(cycle, [entry('1', { body: { ...body, amount_cents: -4500, fixed_id: 'gym' } as Pending['body'] } as Partial<Pending>)])
    expect(got).toMatchObject({ left_cents: 100_500, totals: { fixed_cents: 4500, occasional_cents: 0 } })
    expect(got.fixed[0]!.paid_cents).toBe(4500)
  })
  it('gives back a refund, and leaves out the next cycle and what is not spending', () => {
    const on = (change: object) => withPending(cycle, [entry('1', { body: { ...body, ...change } as Pending['body'] } as Partial<Pending>)])
    expect(on({ kind: 'refund', amount_cents: 700 })).toMatchObject({ left_cents: 100_700, cards: [{ invoice_cents: -700, free_cents: 500_700 }] })
    expect(on({ date: '2026-12-25' })).toMatchObject({ left_cents: 100_000, cards: [{ invoice_cents: 0, future_cents: 1000, free_cents: 499_000 }] })
    expect(on({ kind: 'transfer' })).toEqual(cycle)
    // A goal pays with what was saved before, but the card is still charged.
    expect(on({ goal_id: 'trip' })).toMatchObject({ left_cents: 100_000, totals: cycle.totals, cards: [{ invoice_cents: 1000, free_cents: 499_000 }] })
  })
})
