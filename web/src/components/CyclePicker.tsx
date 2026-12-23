import type { Cycle } from '../api/client'
import { periodName, shiftMonth } from '../lib/dates'
import { Icon } from './icons'

type Props = { cycle?: Cycle; id?: string; go: (id: string) => void; now: string }

export function CyclePicker({ cycle, id = cycle?.id, go, now }: Props) {
  return (
    <div className="month">
      <button className="icon" aria-label="Ciclo anterior" disabled={!id} onClick={() => go(shiftMonth(id!, -1))}>
        <Icon name="back" />
      </button>
      <span aria-live="polite">{cycle ? periodName(cycle, now) : '…'}</span>
      <button className="icon" aria-label="Próximo ciclo" disabled={!id} onClick={() => go(shiftMonth(id!, 1))}>
        <Icon name="forward" />
      </button>
    </div>
  )
}
