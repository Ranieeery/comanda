// Dates are calendar days in the YYYY-MM-DD format, and months are YYYY-MM. They are read as
// UTC only to do the math, so the time zone of the device never changes the day.

const utc = (day: string) => new Date(`${day}T00:00:00Z`)
const iso = (date: Date) => date.toISOString().slice(0, 10)
const text = (options: Intl.DateTimeFormatOptions) => {
  const format = new Intl.DateTimeFormat('pt-BR', { ...options, timeZone: 'UTC' })
  return (day: string) => format.format(utc(day))
}
const weekday = text({ weekday: 'long' })
const dayAndMonth = text({ day: 'numeric', month: 'long' })
const monthOnly = text({ month: 'long' })

const short = text({ month: 'short' })

/** "dez" */
export const shortMonth = (month: string) => short(`${month}-01`).replace('.', '')

export const today = (timeZone: string, now = new Date()) => {
  const parts = new Intl.DateTimeFormat('en', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(now)
  const part = (type: string) => parts.find((p) => p.type === type)!.value
  return `${part('year')}-${part('month')}-${part('day')}`
}

export const monthOf = (day: string) => day.slice(0, 7)

export function shiftMonth(month: string, by: number) {
  const date = utc(`${month}-01`)
  date.setUTCMonth(date.getUTCMonth() + by)
  return monthOf(iso(date))
}

export function monthBounds(month: string) {
  const end = utc(`${shiftMonth(month, 1)}-01`)
  end.setUTCDate(0)
  return { from: `${month}-01`, to: iso(end) }
}

/** "dezembro", or "dezembro de 2025" when it is not the current year. */
export function monthName(month: string, now: string) {
  const name = monthOnly(`${month}-01`)
  return month.slice(0, 4) === now.slice(0, 4) ? name : `${name} de ${month.slice(0, 4)}`
}

/** "Hoje, 22 de dezembro" or "Segunda, 21 de dezembro". */
export function dayTitle(day: string, now: string) {
  const name = weekday(day).replace('-feira', '')
  return `${day === now ? 'Hoje' : name[0]!.toUpperCase() + name.slice(1)}, ${dayAndMonth(day)}`
}
