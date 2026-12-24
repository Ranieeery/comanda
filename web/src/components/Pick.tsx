type Props<T> = { name: string; options: { value: T; label: string; note?: string }[]; value: T; change: (value: T) => void; disabled?: boolean }

/** One of some answers that need explaining, one below the other. */
export const Pick = <T extends string | boolean>({ name, options, value, change, disabled }: Props<T>) => (
  <fieldset className="picks" disabled={disabled}>
    <legend className="sr">{name}</legend>
    {options.map((o) => (
      <label key={String(o.value)} className="pick">
        <input type="radio" name={name} checked={o.value === value} onChange={() => change(o.value)} />
        <span>
          {o.label}
          {o.note && <small>{o.note}</small>}
        </span>
      </label>
    ))}
  </fieldset>
)

/** Follow the tab only, or also count it in what can still be spent. */
export const CountingPick = ({ name, ...rest }: { name: string; value: boolean; change: (value: boolean) => void; disabled?: boolean }) => (
  <Pick
    name="No meu posso gastar"
    options={[
      { value: false, label: 'Só acompanhar', note: `O que pesa é o Pix, quando eu pagar ${name}.` },
      { value: true, label: 'Contar no que posso gastar', note: `Cada compra pesa no dia dela, a partir deste ciclo. O Pix para ${name} não conta de novo.` },
    ]}
    {...rest}
  />
)
