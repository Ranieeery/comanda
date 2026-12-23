import { useState } from 'react'

import { type Account, ApiError } from '../api/client'
import {
  useCreateAccount, useCreateCategory, useDeleteAccount, useDeleteCategory, useRenameAccount, useRenameCategory,
} from '../api/queries'
import { Dialog, Problem } from './Dialog'
import type { ToastMessage } from './Toast'

type Props = {
  kind: 'account' | 'category'
  item?: { id: string; name: string }
  preset?: { kind: Account['kind']; name: string } // of a new account
  close: () => void
  saved?: () => void
  notify: (message: ToastMessage) => void
}

export const kindNames: Record<Account['kind'], string> = { credit_card: 'Cartão de crédito', checking: 'Conta' }

const words = {
  account: { add: 'Adicionar conta', edit: 'Editar conta', erase: 'Excluir conta', erased: 'Conta excluída', warning: 'Só dá para excluir uma conta sem lançamentos.' },
  category: { add: 'Adicionar categoria', edit: 'Editar categoria', erase: 'Excluir categoria', erased: 'Categoria excluída', warning: 'Os lançamentos dela ficam, sem categoria.' },
}

/** Adds, renames or deletes an account or a category. */
export function NameDialog({ kind, item, preset, close, saved, notify }: Props) {
  const [name, setName] = useState(item?.name ?? preset?.name ?? '')
  const [accountKind, setAccountKind] = useState<Account['kind']>(preset?.kind ?? 'credit_card')
  const [missing, setMissing] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const createAccount = useCreateAccount()
  const createCategory = useCreateCategory()
  const renameAccount = useRenameAccount()
  const renameCategory = useRenameCategory()
  const deleteAccount = useDeleteAccount()
  const deleteCategory = useDeleteCategory()

  const text = words[kind]
  const remove = kind === 'account' ? deleteAccount : deleteCategory
  const all = [createAccount, createCategory, renameAccount, renameCategory, remove]
  const busy = all.some((m) => m.isPending)

  function explain() {
    if (missing) return 'Escreva o nome.'
    const error = all.find((m) => m.error)?.error
    if (!error) return ''
    if (!(error instanceof ApiError) || error.status === 0) return 'Sem conexão com o servidor. Tente de novo.'
    if (error.status >= 500) return 'O servidor teve um problema. Tente de novo.'
    if (error.status === 409) return remove.error ? 'Esta conta tem lançamentos. Exclua ou mude a conta deles primeiro.' : `Já existe ${kind === 'account' ? 'uma conta' : 'uma categoria'} com esse nome.`
    if (error.status === 404) return 'Já foi excluída em outro aparelho.'
    return 'O servidor não aceitou esse nome.'
  }

  async function submit() {
    setMissing(!name.trim())
    if (!name.trim() || busy) return
    all.forEach((m) => m.reset())
    try {
      if (item) await (kind === 'account' ? renameAccount : renameCategory).mutateAsync({ id: item.id, name })
      else if (kind === 'account') await createAccount.mutateAsync({ kind: accountKind, name })
      else await createCategory.mutateAsync(name)
    } catch {
      return // shown below
    }
    close()
    saved?.()
  }

  async function erase() {
    setMissing(false)
    if (!confirming) return setConfirming(true)
    all.forEach((m) => m.reset())
    try {
      await remove.mutateAsync(item!.id)
    } catch {
      return
    }
    notify({ text: text.erased })
    close()
  }

  const problem = explain()
  return (
    <Dialog title={item ? text.edit : text.add} busy={busy} close={close} submit={submit}>
      {kind === 'account' && !item && !preset && (
        <fieldset className="chips">
          <legend className="sr">Tipo de conta</legend>
          {(['credit_card', 'checking'] as const).map((value) => (
            <label key={value}>
              <input type="radio" name="kind" checked={accountKind === value} onChange={() => setAccountKind(value)} />
              {kindNames[value]}
            </label>
          ))}
        </fieldset>
      )}
      <label className="field">
        <span>Nome</span>
        <input data-focus="" maxLength={60} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      {problem && <Problem text={problem} />}
      <button className="btn" disabled={busy}>{item ? 'Salvar nome' : text.add}</button>
      {item && (
        <>
          {confirming && <p className="soft">{text.warning}</p>}
          <button type="button" className="btn quiet" disabled={busy} onClick={erase}>
            {confirming ? 'Excluir mesmo assim' : text.erase}
          </button>
        </>
      )}
    </Dialog>
  )
}
