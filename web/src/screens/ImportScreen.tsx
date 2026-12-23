import { type ChangeEvent, useRef, useState } from 'react'

import { ApiError, type Fixed, type Import, type NewImport, type Review, type ReviewItem } from '../api/client'
import { useAccounts, useCategories, useCycle, useImport, useImports, useReviewImport, useUndoImport } from '../api/queries'
import { Problem } from '../components/Dialog'
import { NameDialog } from '../components/NameDialog'
import type { ToastMessage } from '../components/Toast'
import { dayTitle } from '../lib/dates'
import { money } from '../lib/money'

type Notify = (message: ToastMessage) => void

const maxFile = 1 << 20

/** What the user decided about an entry, on top of what the review proposed. */
type Decision = { ignore?: boolean; separate?: boolean; choice?: string }

// The same field chooses a category, a fixed expense or a transfer.
const transferOption = 'transfer'
const fixedOption = (id: string) => `fixed ${id}`

export function ImportScreen({ now, notify }: { now: string; notify: Notify }) {
  const accounts = useAccounts()
  const review = useReviewImport()
  const [file, setFile] = useState<File>()
  const [tooBig, setTooBig] = useState(false)
  const [creating, setCreating] = useState(false)

  function open(event: ChangeEvent<HTMLInputElement>) {
    const chosen = event.target.files?.[0]
    event.target.value = '' // so that the same file can be chosen again
    if (!chosen) return
    setTooBig(chosen.size > maxFile)
    setFile(chosen)
    review.reset()
    if (chosen.size <= maxFile) review.mutate({ file: chosen })
  }
  const start = () => {
    setFile(undefined)
    review.reset()
  }

  const read = review.data
  const options = accounts.data?.filter((a) => a.kind === read?.account_kind) ?? []
  const card = read?.account_kind === 'credit_card'
  return (
    <>
      <header className="top">
        <h1>Importar</h1>
      </header>
      <div className="page">
        {read?.account_id && file ? (
          <ReviewList
            key={`${file.name} ${file.lastModified} ${review.submittedAt}`}
            review={read}
            now={now}
            notify={notify}
            done={start}
            again={() => review.mutate({ file, account: read.account_id! })}
          />
        ) : read && file ? (
          <section>
            <h2 className="lead">{options.length ? 'Este extrato é de qual conta?' : `Este arquivo é de ${card ? 'um cartão' : 'uma conta'} que ainda não existe aqui.`}</h2>
            <div className="stack">
              {options.map((a) => (
                <button key={a.id} className="btn quiet" onClick={() => review.mutate({ file, account: a.id })}>{a.name}</button>
              ))}
              {!options.length && <button className="btn" onClick={() => setCreating(true)}>Adicionar {card ? 'cartão' : 'conta'}</button>}
              <button className="btn quiet" onClick={start}>Escolher outro arquivo</button>
            </div>
          </section>
        ) : (
          <>
            <p className="lead">
              No app do Nubank, exporte a fatura do cartão ou o extrato da conta em OFX. Nada é gravado antes de você revisar, e o arquivo não fica
              guardado.
            </p>
            <label className="btn file">
              {review.isPending ? 'Lendo o arquivo' : 'Escolher arquivo OFX'}
              <input type="file" disabled={review.isPending} onChange={open} />
            </label>
            {tooBig && <Problem text="O arquivo passa de 1 MB. Exporte um período menor." />}
            {review.error && <Problem text={explainReview(review.error)} />}
            <History now={now} notify={notify} />
          </>
        )}
      </div>
      {creating && read && file && (
        <NameDialog
          kind="account"
          preset={{ kind: read.account_kind, name: card ? 'Cartão Nubank' : 'Conta Nubank' }}
          close={() => setCreating(false)}
          saved={() => review.mutate({ file })}
          notify={notify}
        />
      )}
    </>
  )
}

function explainReview(error: Error) {
  if (!(error instanceof ApiError) || error.status === 0) return 'Sem conexão com o servidor. Tente de novo.'
  if (error.fields.file) return 'Não reconheci este arquivo. Exporte de novo, no formato OFX.'
  return 'Não consegui ler o arquivo. Tente de novo.'
}

type ReviewProps = { review: Review; now: string; notify: Notify; done: () => void; again: () => void }

function ReviewList({ review, now, notify, done, again }: ReviewProps) {
  const categories = useCategories().data ?? []
  const fixed = useCycle(now).data?.fixed ?? []
  const save = useImport()
  // One ID per content: a repeated attempt does not import twice, and a corrected one is another.
  const id = useRef<{ content: string; id: string }>(undefined)
  const [decisions, setDecisions] = useState<Record<string, Decision>>({})
  const decide = (key: string, change: Decision) => setDecisions((all) => ({ ...all, [key]: { ...all[key], ...change } }))

  const doubts = review.items.filter((i) => i.match && !i.match.sure)
  const sure = review.items.filter((i) => i.match?.sure)
  const fresh = review.items.filter((i) => !i.match)
  const included = review.items.filter((i) => !decisions[i.key]?.ignore).length

  // When it is the same purchase, what was chosen before is the starting point.
  const base = (item: ReviewItem) => (item.match && !decisions[item.key]?.separate ? item.match : item)
  const chosen = (item: ReviewItem) => {
    const { kind, category_id, fixed_id } = base(item)
    return decisions[item.key]?.choice ?? (kind === 'transfer' ? transferOption : fixed_id ? fixedOption(fixed_id) : (category_id ?? ''))
  }

  function submit() {
    const items: NewImport['items'] = review.items.map((entry) => {
      const { match, ...item } = entry
      const decision = decisions[item.key] ?? {}
      const choice = chosen(entry)
      const { kind, category_id } = base(entry)
      const transfer = choice === transferOption
      const fixed_id = choice.startsWith(fixedOption('')) ? choice.slice(fixedOption('').length) : null
      const category = fixed_id ? (category_id ?? fixed.find((f) => f.id === fixed_id)?.category_id) : choice
      const plain = item.amount_cents < 0 ? 'expense' : review.account_kind === 'credit_card' ? 'refund' : 'income'
      return {
        ...item,
        kind: transfer ? 'transfer' : kind === 'transfer' ? plain : kind,
        category_id: transfer ? null : category || null,
        fixed_id,
        action: decision.ignore ? 'ignore' : match && !decision.separate ? 'link' : 'create',
        transaction_id: match && !decision.ignore && !decision.separate ? match.transaction_id : null,
      }
    })
    const content = JSON.stringify(items)
    if (id.current?.content !== content) id.current = { content, id: crypto.randomUUID() }
    save.mutate(
      { id: id.current.id, account_id: review.account_id!, from: review.from, to: review.to, items },
      {
        onSuccess: () => {
          notify({ text: 'Importação concluída' })
          done()
          location.hash = 'extrato'
        },
      },
    )
  }

  const row = (item: ReviewItem) => (
    <Row key={item.key} item={item} now={now} decision={decisions[item.key] ?? {}} choice={chosen(item)} categories={categories} fixed={fixed} decide={(change) => decide(item.key, change)} />
  )
  if (!review.items.length) {
    return (
      <div className="empty">
        <p>{review.known ? `Os ${review.known} lançamentos deste arquivo já foram importados.` : 'Este arquivo não tem lançamentos.'}</p>
        <button className="btn quiet" onClick={done}>Escolher outro arquivo</button>
      </div>
    )
  }
  const stale = save.error instanceof ApiError && save.error.status === 409
  return (
    <>
      <p className="lead">
        {review.items.length === 1 ? '1 lançamento novo' : `${review.items.length} lançamentos novos`} no arquivo.
        {review.known > 0 && ` Outros ${review.known} já tinham sido importados.`}
      </p>
      {doubts.length > 0 && (
        <section>
          <div className="head"><h2>É a mesma compra?</h2></div>
          <ul className="rows">{doubts.map(row)}</ul>
        </section>
      )}
      {fresh.length > 0 && (
        <section className={doubts.length ? 'block' : undefined}>
          <div className="head"><h2>Novos</h2></div>
          <ul className="rows">{fresh.map(row)}</ul>
        </section>
      )}
      {sure.length > 0 && (
        <details className="block">
          <summary>{sure.length === 1 ? '1 já estava lançado' : `${sure.length} já estavam lançados`}, e agora o banco confirma</summary>
          <ul className="rows">{sure.map(row)}</ul>
        </details>
      )}
      <div className="actions">
        {save.error && (
          <Problem text={stale ? 'Algo mudou desde a revisão. Revise o arquivo de novo.' : 'Não consegui importar, e nada foi gravado pela metade. Tente de novo.'} />
        )}
        {stale ? (
          <button className="btn" onClick={again}>Revisar de novo</button>
        ) : (
          <button className="btn" disabled={save.isPending} onClick={submit}>
            {save.isPending ? 'Importando' : included === 1 ? 'Importar 1 lançamento' : `Importar ${included} lançamentos`}
          </button>
        )}
        <button className="btn quiet" disabled={save.isPending} onClick={done}>Cancelar</button>
      </div>
    </>
  )
}

type RowProps = {
  item: ReviewItem
  now: string
  decision: Decision
  choice: string
  categories: { id: string; name: string }[]
  fixed: Fixed[]
  decide: (change: Decision) => void
}

function Row({ item, now, decision, choice, categories, fixed, decide }: RowProps) {
  const suggested = item.match?.fixed_id ?? item.fixed_id
  const coming = item.installment && !item.match?.expected ? item.installment.count - item.installment.number : 0
  return (
    <li className={decision.ignore ? 'review out' : 'review'}>
      <div className="line">
        <span>
          <b>{item.description}</b>
          <small>
            {dayTitle(item.date, now)}
            {item.installment && `, parcela ${item.installment.number} de ${item.installment.count}`}
            {item.kind === 'refund' && ', estorno'}
          </small>
        </span>
        <span className={item.amount_cents > 0 && choice !== transferOption ? 'in' : undefined}>
          {item.amount_cents > 0 && '+'}
          {money(Math.abs(item.amount_cents))}
        </span>
      </div>
      {!decision.ignore && item.match && !item.match.expected && (
        <fieldset className="chips">
          <legend>
            Você lançou {item.match.description}, {money(Math.abs(item.match.amount_cents))}, {dayTitle(item.match.date, now).toLowerCase()}.
          </legend>
          {[false, true].map((separate) => (
            <label key={String(separate)}>
              <input type="radio" name={item.key} checked={!!decision.separate === separate} onChange={() => decide({ separate })} />
              {separate ? 'São duas compras' : 'É a mesma'}
            </label>
          ))}
        </fieldset>
      )}
      {!decision.ignore && coming > 0 && (
        <p className="soft">{coming === 1 ? 'Cria também a parcela que falta.' : `Cria também as ${coming} parcelas que faltam.`}</p>
      )}
      <div className="choice">
        {!decision.ignore && (
          <select aria-label={`Categoria ou gasto fixo de ${item.description}`} value={choice} onChange={(e) => decide({ choice: e.target.value })}>
            <option value="">Sem categoria</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
            {!item.installment && item.kind !== 'income' && (fixed.length > 0 || suggested) && (
              <optgroup label="Gastos fixos">
                {fixed.map((f) => (
                  <option key={f.id} value={fixedOption(f.id)}>{f.name}</option>
                ))}
                {suggested && !fixed.some((f) => f.id === suggested) && <option value={fixedOption(suggested)}>Gasto fixo encerrado</option>}
              </optgroup>
            )}
            {!item.installment && <option value={transferOption}>Entre minhas contas (não é gasto)</option>}
          </select>
        )}
        <button className="link" onClick={() => decide({ ignore: !decision.ignore })}>
          {decision.ignore ? 'Incluir' : 'Deixar de fora'}
          <span className="sr"> {item.description}</span>
        </button>
      </div>
    </li>
  )
}

function History({ now, notify }: { now: string; notify: Notify }) {
  const imports = useImports()
  const accounts = new Map(useAccounts().data?.map((a) => [a.id, a.name]))
  const undo = useUndoImport()
  const [confirming, setConfirming] = useState('')
  if (!imports.data?.length) return null

  const summary = (i: Import) =>
    [
      i.created && (i.created === 1 ? '1 criado' : `${i.created} criados`),
      i.linked && (i.linked === 1 ? '1 confirmado' : `${i.linked} confirmados`),
      i.ignored && (i.ignored === 1 ? '1 deixado de fora' : `${i.ignored} deixados de fora`),
    ].filter(Boolean).join(', ')
  const run = (id: string) =>
    undo.mutate(id, {
      onSuccess: () => {
        setConfirming('')
        notify({ text: 'Importação desfeita' })
      },
    })
  return (
    <section className="block">
      <div className="head"><h2>Importações</h2></div>
      {undo.error && <Problem text="Não consegui desfazer. Tente de novo." />}
      <ul className="rows">
        {imports.data.map((i) => (
          <li key={i.id} className="review">
            <div className="line">
              <span>
                <b>{accounts.get(i.account_id)}</b>
                <small>
                  {dayTitle(i.from, now)} a {dayTitle(i.to, now).toLowerCase()}
                </small>
                <small>{summary(i)}</small>
              </span>
              {i.latest && confirming !== i.id && (
                <button className="link" onClick={() => setConfirming(i.id)}>Desfazer</button>
              )}
            </div>
            {confirming === i.id && (
              <>
                <p className="soft">O que ela criou será apagado, inclusive o que você mudou depois. O que você lançou à mão volta como estava.</p>
                <button className="btn quiet" disabled={undo.isPending} onClick={() => run(i.id)}>Desfazer importação</button>
              </>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
