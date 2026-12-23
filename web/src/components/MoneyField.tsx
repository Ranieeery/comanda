import { amount, typedCents } from '../lib/money'

type Props = { label: string; cents: number; change: (cents: number) => void; placeholder?: string; focus?: boolean }

export const MoneyField = ({ label, cents, change, placeholder = '0,00', focus }: Props) => (
  <label className="field">
    <span>{label}</span>
    <input
      data-focus={focus ? '' : undefined}
      inputMode="numeric"
      autoComplete="off"
      placeholder={placeholder}
      value={cents ? amount(cents) : ''}
      onChange={(e) => change(typedCents(e.target.value))}
    />
  </label>
)
