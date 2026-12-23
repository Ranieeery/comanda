import { usePastCycles } from '../api/queries'
import { Back } from '../components/Back'
import { Failed } from '../components/Failed'
import { periodName } from '../lib/dates'
import { money } from '../lib/money'

/** The result of each cycle that ended. */
export function PastCycles({ now, go }: { now: string; go: (cycle: string) => void }) {
  const past = usePastCycles(now)
  return (
    <>
      <Back title="Ciclos anteriores" />
      <div className="page">
        {past.isError && !past.data && <Failed retry={past.refetch} />}
        {past.isPending && <p className="empty soft" role="status">Carregando</p>}
        {past.data?.length === 0 && <p className="empty">Quando este ciclo acabar, o resultado dele fica aqui: quanto sobrou e quanto você guardou de verdade.</p>}
        {past.data && past.data.length > 0 && (
          <ul className="card tight rows">
            {past.data.map((c) => (
              <li key={c.id}>
                <button className="row" onClick={() => go(c.id)}>
                  <span>
                    <b className="period">{periodName(c, now)}</b>
                    <small className={c.left_cents < 0 ? 'late' : undefined}>
                      {c.left_cents < 0 ? `Passou ${money(-c.left_cents)}` : `Sobrou ${money(c.left_cents)}`}
                    </small>
                  </span>
                  <span>
                    {money(Math.abs(c.saved_cents))}
                    <small>{c.saved_cents < 0 ? 'faltaram' : 'guardados'}</small>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>
    </>
  )
}
