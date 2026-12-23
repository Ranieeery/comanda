import { useRef, useState } from 'react'

import { type Account, ApiError, type Category } from '../api/client'
import {
  useCreateAccount, useCreateCategory, useDeleteAccount, useDeleteCategory, useRenameAccount, useSetCard, useUpdateCategory,
} from '../api/queries'
import { Dialog, Problem } from './Dialog'
import { categoryIcons, Tile } from './icons'
import { MoneyField } from './MoneyField'
import type { ToastMessage } from './Toast'

type Props = {
  kind: 'account' | 'category'
  item?: { id: string; name: string } & Partial<Account & Category>
  preset?: { kind: Account['kind']; name: string } // of a new account
  close: () => void
  saved?: () => void
  notify: (message: ToastMessage) => void
}

export const kindNames: Record<Account['kind'], string> = { credit_card: 'Cartão de crédito', checking: 'Conta' }

const words = {
  account: { add: 'Adicionar conta', edit: 'Editar conta', erase: 'Excluir conta', erased: 'Conta excluída', warning: 'Só dá para excluir uma conta sem lançamentos e sem gastos fixos.' },
  category: { add: 'Adicionar categoria', edit: 'Editar categoria', erase: 'Excluir categoria', erased: 'Categoria excluída', warning: 'Os lançamentos dela ficam, sem categoria.' },
}

/** Adds, changes or deletes an account or a category. */
export function NameDialog({ kind, item, preset, close, saved, notify }: Props) {
  const [name, setName] = useState(item?.name ?? preset?.name ?? '')
  const [accountKind, setAccountKind] = useState<Account['kind']>(preset?.kind ?? 'credit_card')
  const [dueDay, setDueDay] = useState(item?.due_day ?? 0)
  const [limit, setLimit] = useState(item?.limit_cents ?? 0)
  const [icon, setIcon] = useState(item?.icon ?? 'tag')
  const [missing, setMissing] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const createAccount = useCreateAccount()
  const createCategory = useCreateCategory()
  const renameAccount = useRenameAccount()
  const updateCategory = useUpdateCategory()
  const setCard = useSetCard()
  const created = useRef<string>(undefined) // when only the rest failed
  const deleteAccount = useDeleteAccount()
  const deleteCategory = useDeleteCategory()

  const text = words[kind]
  const isCard = kind === 'account' && !preset && (item?.kind ?? accountKind) === 'credit_card'
  const remove = kind === 'account' ? deleteAccount : deleteCategory
  const all = [createAccount, createCategory, renameAccount, updateCategory, setCard, remove]
  const busy = all.some((m) => m.isPending)

  function explain() {
    if (missing) return 'Escreva o nome.'
    const error = all.find((m) => m.error)?.error
    if (!error) return ''
    if (!(error instanceof ApiError) || error.status === 0) return 'Sem conexão com o servidor. Tente de novo.'
    if (error.status >= 500) return 'O servidor teve um problema. Tente de novo.'
    if (error.status === 409) return remove.error ? 'Esta conta tem lançamentos ou gastos fixos. Exclua ou mude a conta deles primeiro.' : `Já existe ${kind === 'account' ? 'uma conta' : 'uma categoria'} com esse nome.`
    if (error.status === 404) return 'Já foi excluída em outro aparelho.'
    return 'O servidor não aceitou esse nome.'
  }

  async function submit() {
    setMissing(!name.trim())
    if (!name.trim() || busy) return
    all.forEach((m) => m.reset())
    try {
      const id = item?.id ?? created.current
      if (id) await (kind === 'account' ? renameAccount.mutateAsync({ id, name }) : updateCategory.mutateAsync({ id, name, icon }))
      else if (kind === 'account') created.current = (await createAccount.mutateAsync({ kind: accountKind, name })).id
      else await createCategory.mutateAsync({ name, icon })
      if (isCard && (dueDay !== (item?.due_day ?? 0) || limit !== (item?.limit_cents ?? 0))) {
        await setCard.mutateAsync({ id: (item?.id ?? created.current)!, due_day: dueDay || null, limit_cents: limit || null })
      }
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
      {kind === 'account' && !item && !preset && !created.current && (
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
      {kind === 'category' && (
        <fieldset className="chips icons">
          <legend>Ícone e cor</legend>
          {(Object.keys(categoryIcons) as Category['icon'][]).map((value) => (
            <label key={value}>
              <input type="radio" name="icon" aria-label={categoryIcons[value].label} checked={icon === value} onChange={() => setIcon(value)} />
              <Tile category={value} />
            </label>
          ))}
        </fieldset>
      )}
      {isCard && (
        <>
          <div className="two">
            <label className="field">
              <span>Vencimento da fatura</span>
              <select value={dueDay} onChange={(e) => setDueDay(Number(e.target.value))}>
                <option value={0}>Não informado</option>
                {Array.from({ length: 31 }, (_, i) => i + 1).map((n) => (
                  <option key={n} value={n}>Dia {n}</option>
                ))}
              </select>
            </label>
            <MoneyField label="Limite" cents={limit} change={setLimit} placeholder="Não informado" />
          </div>
          <p className="soft">O ciclo do app acompanha a fatura, que fecha 7 dias antes do vencimento.</p>
        </>
      )}
      {problem && <Problem text={problem} />}
      <button className="btn" disabled={busy}>{item ? (isCard || kind === 'category' ? 'Salvar alterações' : 'Salvar nome') : text.add}</button>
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
