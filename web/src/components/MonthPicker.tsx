import { monthName, shiftMonth } from '../lib/dates'
import { Icon } from './icons'

export function MonthPicker({ month, setMonth, now }: { month: string; setMonth: (month: string) => void; now: string }) {
  return (
    <div className="month">
      <button className="icon" aria-label="Mês anterior" onClick={() => setMonth(shiftMonth(month, -1))}>
        <Icon name="back" />
      </button>
      <span aria-live="polite">{monthName(month, now)}</span>
      <button className="icon" aria-label="Próximo mês" onClick={() => setMonth(shiftMonth(month, 1))}>
        <Icon name="forward" />
      </button>
    </div>
  )
}
