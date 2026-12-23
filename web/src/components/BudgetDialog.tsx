import { useState } from 'react'

import type { Cycle } from '../api/client'
import { useSetPlan } from '../api/queries'
import { explain } from '../lib/errors'
import { money } from '../lib/money'
import { Dialog, Problem } from './Dialog'
import { MoneyField } from './MoneyField'

/** The income and what to save. */
export function BudgetDialog({ cycle, close }: { cycle: Cycle; close: () => void }) {
  const [income, setIncome] = useState(cycle.plan?.income_cents ?? 0)
  const [save, setSave] = useState(cycle.plan?.save_cents ?? 0)
  const [missing, setMissing] = useState(false)
  const set = useSetPlan()

  function submit() {
    setMissing(!income)
    if (income && !set.isPending) set.mutate({ cycle: cycle.id, income_cents: income, save_cents: save }, { onSuccess: close })
  }
  return (
    <Dialog title="Renda e valor a guardar" busy={set.isPending} close={close} submit={submit}>
      <MoneyField label="Quanto entra por ciclo" cents={income} change={setIncome} focus />
      <MoneyField label="Quanto você quer guardar" cents={save} change={setSave} />
      {income > 0 && (
        <p className="soft">
          {save > income ? 'O valor a guardar passa da renda.' : `Ficam ${money(income - save)} para os gastos do ciclo.`} Vale deste ciclo em diante.
        </p>
      )}
      {missing && !income ? <Problem text="Digite quanto entra por ciclo." /> : set.error && <Problem text={explain(set.error)} />}
      <button className="btn" disabled={set.isPending}>Salvar</button>
    </Dialog>
  )
}
