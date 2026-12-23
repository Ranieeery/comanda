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

export function shiftDay(day: string, by: number) {
  const date = utc(day)
  date.setUTCDate(date.getUTCDate() + by)
  return iso(date)
}

/** "dezembro", or "dezembro de 2025" when it is not the current year. */
export function monthName(month: string, now: string) {
  const name = monthOnly(`${month}-01`)
  return month.slice(0, 4) === now.slice(0, 4) ? name : `${name} de ${month.slice(0, 4)}`
}

/** "24 de dezembro", or "24 de dezembro de 2025" when it is not the current year. */
export const dayName = (day: string, now: string) => dayAndMonth(day) + (day.slice(0, 4) === now.slice(0, 4) ? '' : ` de ${day.slice(0, 4)}`)

/** "24 dez", or "24 dez 2025" when it is not the current year. */
export const shortDay = (day: string, now: string) =>
  `${Number(day.slice(8))} ${shortMonth(monthOf(day))}${day.slice(0, 4) === now.slice(0, 4) ? '' : ` ${day.slice(0, 4)}`}`

/** "24 nov a 24 dez", or the name of the month when the cycle is a whole one. */
export function periodName({ from, to }: { from: string; to: string }, now: string) {
  if (monthOf(from) === monthOf(to) && from.endsWith('-01')) return monthName(monthOf(from), now)
  const name = (day: string) => `${Number(day.slice(8))} ${shortMonth(monthOf(day))}`
  const old = to.slice(0, 4) !== now.slice(0, 4) && from.slice(0, 4) !== now.slice(0, 4)
  return `${name(from)} a ${name(to)}${old ? ` de ${to.slice(0, 4)}` : ''}`
}

/** "hoje, 14:32" or "22 dez, 14:32" */
export function moment(at: Date, timeZone: string, now: string) {
  const day = today(timeZone, at)
  const time = new Intl.DateTimeFormat('pt-BR', { timeZone, hour: '2-digit', minute: '2-digit' }).format(at)
  return `${day === now ? 'hoje' : shortDay(day, now)}, ${time}`
}

/** "Hoje, 22 de dezembro", "Segunda, 21 de dezembro", or with the year when it is not the current one. */
export function dayTitle(day: string, now: string) {
  const name = weekday(day).replace('-feira', '')
  return `${day === now ? 'Hoje' : name[0]!.toUpperCase() + name.slice(1)}, ${dayName(day, now)}`
}
