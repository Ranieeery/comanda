import { usePeople } from '../api/queries'
import { money } from '../lib/money'
import { sharedCents, sharesOf, type Split } from '../lib/shares'
import { MoneyField } from './MoneyField'

type Props = { split: Split; change: (split: Split) => void; cents: number; now: string; addPerson: () => void }

const modes: [Split['mode'], string][] = [['mine', 'Só minha'], ['split', 'Dividir'], ['other', 'De outra pessoa']]

/** Whose a purchase is. */
export function ShareFields({ split, change, cents, now, addPerson }: Props) {
  const all = usePeople(now).data ?? []
  const chosen = (id: string) => split.people.some((p) => p.id === id)
  const people = [...all].sort((a, b) => Number(a.closed) - Number(b.closed)) // a new entry opens the tab again
  const shares = sharesOf(split, cents)

  function choose(mode: Split['mode']) {
    if (mode !== 'mine' && !people.length) addPerson()
    const open = people.filter((p) => !p.closed)
    const alone = open.length === 1 ? [{ id: open[0]!.id }] : []
    const before = split.people.length ? split.people.map(({ id }) => ({ id })) : alone
    change({ mode, people: mode === 'mine' ? [] : mode === 'other' ? before.slice(0, 1) : before })
  }
  function toggle(id: string) {
    if (split.mode === 'other') return change({ ...split, people: [{ id }] })
    // With one more or one less, the equal parts are others.
    change({ ...split, people: chosen(id) ? split.people.filter((p) => p.id !== id) : [...split.people, { id }] })
  }

  return (
    <>
      <fieldset className="chips">
        <legend>De quem é</legend>
        {modes.map(([mode, label]) => (
          <label key={mode}>
            <input type="radio" name="whose" checked={split.mode === mode} onChange={() => choose(mode)} />
            {label}
          </label>
        ))}
      </fieldset>
      {split.mode !== 'mine' && (
        <fieldset className="chips">
          <legend>{split.mode === 'other' ? 'Pôr na comanda de' : 'Dividir com'}</legend>
          {people.map((p) => (
            <label key={p.id}>
              <input type={split.mode === 'other' ? 'radio' : 'checkbox'} name="person" checked={chosen(p.id)} onChange={() => toggle(p.id)} />
              {p.name}{p.closed && ' (fechada)'}
            </label>
          ))}
          <button type="button" className="chip" onClick={addPerson}>Nova pessoa</button>
        </fieldset>
      )}
      {split.mode === 'split' && split.people.length > 0 && cents > 0 && (
        <>
          <div className="two">
            {split.people.map((p, i) => (
              <MoneyField
                key={p.id}
                label={`Parte de ${all.find((x) => x.id === p.id)?.name ?? '…'}`}
                cents={shares[i]!.amount_cents}
                change={(typed) => change({ ...split, people: split.people.map((x) => (x.id === p.id ? { ...x, cents: typed } : x)) })}
              />
            ))}
          </div>
          <p className="soft">
            {sharedCents(shares) > cents ? 'As partes passam do valor da compra.' : `Sua parte fica em ${money(cents - sharedCents(shares))}.`}
          </p>
        </>
      )}
    </>
  )
}
