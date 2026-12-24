import { isHidden } from './hidden'

const decimal = new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const whole = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 0 })
export const dots = '••••'

/** "1.234,56", without the sign. For what is being typed, which always shows. */
export const amount = (cents: number) => decimal.format(Math.abs(cents) / 100)

/** The same, for the screen: the person may be hiding the values. */
export const shown = (cents: number) => (isHidden() ? dots : amount(cents))

/** "−" before a negative one. Hidden, the sign would also tell something. */
export const sign = (cents: number) => (cents < 0 && !isHidden() ? '−' : '')

/** "R$ 1.234,56" or "−R$ 1.234,56", kept on one line. */
export const money = (cents: number) => `${sign(cents)}R$\u00a0${shown(cents)}`

/** In a list of transactions, where most go out, only what comes in has a sign: "+R$ 1.234,56". */
export const listed = (cents: number) => `${cents > 0 && !isHidden() ? '+' : ''}${money(Math.abs(cents))}`

/** For an amount that the service did not tell. */
export const unknown = `R$\u00a0${dots}`

/** "R$ 1.235", for estimates and differences. */
export const roughly = (cents: number) => `R$\u00a0${isHidden() ? dots : whole.format(Math.abs(cents) / 100)}`

/** What was typed, filling the cents first as in a card machine: "1234" is R$ 12,34. */
export const typedCents = (text: string) => Number(text.replace(/\D/g, '').slice(0, 11))
