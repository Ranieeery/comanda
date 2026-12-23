import { useState } from 'react'

import type { Person } from '../api/client'
import { useCreatePerson, useDeletePerson, useUpdatePerson } from '../api/queries'
import { explain } from '../lib/errors'
import { Dialog, Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = {
  person?: Person
  now: string
  close: () => void
  saved?: (id: string) => void
  deleted?: () => void
  notify: (message: ToastMessage) => void
}

/** Opens a tab, or changes one. */
export function PersonDialog({ person, now, close, saved, deleted, notify }: Props) {
  const [name, setName] = useState(person?.name ?? '')
  const [missing, setMissing] = useState(false)
  const create = useCreatePerson(now)
  const update = useUpdatePerson(now)
  const remove = useDeletePerson()
  const all = [create, update, remove]
  const busy = all.some((m) => m.isPending)

  async function change(closed: boolean, newName: string, done?: string) {
    setMissing(false)
    all.forEach((m) => m.reset())
    try {
      const { id } = person ? await update.mutateAsync({ id: person.id, name: newName, closed }) : await create.mutateAsync(newName)
      if (done) notify({ text: done })
      close()
      saved?.(id)
    } catch {
      // shown below
    }
  }
  async function erase() {
    setMissing(false)
    all.forEach((m) => m.reset())
    try {
      await remove.mutateAsync(person!.id)
    } catch {
      return
    }
    notify({ text: 'Comanda excluída' })
    close()
    deleted?.()
  }

  const taken = `Já existe uma comanda de ${name.trim()}.`
  const problem = missing
    ? 'Escreva o nome.'
    : create.error
      ? explain(create.error, { 409: taken })
      : update.error
        ? explain(update.error, { 409: update.variables?.closed && !person?.closed ? 'Ainda há algo para pagar nesta comanda, agora ou nos próximos ciclos.' : taken, 404: 'Esta comanda foi excluída em outro aparelho.' })
        : remove.error && explain(remove.error, { 409: 'Esta comanda já tem lançamentos. Feche em vez de excluir.', 404: 'Já foi excluída em outro aparelho.' })
  return (
    <Dialog
      title={person ? `Comanda de ${person.name}` : 'Abrir uma comanda'}
      busy={busy}
      close={close}
      submit={() => (name.trim() ? !busy && void change(person?.closed ?? false, name.trim()) : setMissing(true))}
    >
      <label className="field">
        <span>{person ? 'Nome' : 'Com quem'}</span>
        <input data-focus="" maxLength={30} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      {!person && <p className="soft">A pessoa não precisa ter o app. Só o nome fica guardado.</p>}
      {problem && <Problem text={problem} />}
      <button className="btn" disabled={busy}>{person ? 'Salvar nome' : 'Abrir comanda'}</button>
      {person && (
        <>
          <button
            type="button"
            className="btn quiet"
            disabled={busy}
            onClick={() => void change(!person.closed, name.trim() || person.name, person.closed ? 'Comanda reaberta' : 'Comanda fechada')}
          >
            {person.closed ? 'Reabrir a comanda' : 'Fechar a comanda'}
          </button>
          <button type="button" className="btn quiet" disabled={busy} onClick={() => void erase()}>Excluir</button>
        </>
      )}
    </Dialog>
  )
}
