import { useState } from 'react'

import type { Share } from '../api/client'
import { usePeople } from '../api/queries'
import { money } from '../lib/money'
import { onlyKnown, sharesOf, type Split, splitOf, splitProblem } from '../lib/shares'
import { Dialog, Problem } from './Dialog'
import { PersonDialog } from './PersonDialog'
import { ShareFields } from './ShareFields'
import type { ToastMessage } from './Toast'

type Props = {
  title: string
  cents: number
  shares: Share[]
  hint?: string | null // who was last chosen for this store
  repeats: boolean // it has instalments to come
  now: string
  close: () => void
  choose: (shares: Share[]) => void
  notify: (message: ToastMessage) => void
}

/** Says whose an entry of a statement is, before importing it. */
export function ShareDialog({ title, cents, shares, hint, repeats, now, close, choose, notify }: Props) {
  const people = usePeople(now).data
  const [chosen, setSplit] = useState<Split>(() => (!shares.length && hint ? { mode: 'other', people: [{ id: hint }] } : splitOf(shares, cents)))
  const split = onlyKnown(chosen, people)
  const [problem, setProblem] = useState('')
  const [adding, setAdding] = useState(false)
  function submit() {
    const wrong = splitProblem(split, cents)
    setProblem(wrong)
    if (wrong) return
    choose(sharesOf(split, cents))
    close()
  }
  return (
    <>
      <Dialog title={title} busy={false} close={close} submit={submit}>
        <p className="big-line">{money(cents)}</p>
        <ShareFields split={split} change={setSplit} cents={cents} now={now} addPerson={() => setAdding(true)} />
        {repeats && split.mode !== 'mine' && <p className="soft">As próximas parcelas seguem a mesma divisão.</p>}
        {problem && <Problem text={problem} />}
        <button className="btn">Pronto</button>
      </Dialog>
      {adding && (
        <PersonDialog now={now} close={() => setAdding(false)} notify={notify} saved={(id) => setSplit((s) => withPerson(s, id))} />
      )}
    </>
  )
}

/** Chooses someone who has just got a tab. */
export const withPerson = (split: Split, id: string): Split =>
  split.mode === 'split' ? { ...split, people: [...split.people, { id }] } : { mode: 'other', people: [{ id }] }
