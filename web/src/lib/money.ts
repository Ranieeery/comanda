const decimal = new Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

/** "1.234,56", without the sign. */
export const amount = (cents: number) => decimal.format(Math.abs(cents) / 100)

/** "R$ 1.234,56" or "−R$ 1.234,56", kept on one line. */
export const money = (cents: number) => `${cents < 0 ? '−' : ''}R$\u00a0${amount(cents)}`

/** What was typed, filling the cents first as in a card machine: "1234" is R$ 12,34. */
export const typedCents = (text: string) => Number(text.replace(/\D/g, '').slice(0, 11))
