type Props<T> = { name: string; options: { value: T; label: string; note?: string }[]; value: T | undefined; change: (value: T) => void }

/** One of some answers that need explaining, one below the other. */
export const Pick = <T extends string | boolean>({ name, options, value, change }: Props<T>) => (
  <fieldset className="picks">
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

/** When to see how much is in the tab. Nothing is chosen before, because what was seen cannot be unseen. */
export const HidingPick = (props: { value: boolean | undefined; change: (value: boolean) => void }) => (
  <Pick
    name="Quando ver o valor"
    options={[
      { value: true, label: 'Só quando a fatura fechar', note: 'Até lá, vejo que a comanda existe, mas não quanto devo.' },
      { value: false, label: 'Sempre', note: 'Cada compra aparece com o valor assim que entra.' },
    ]}
    {...props}
  />
)

/** Follow the tab only, or also count it in what can still be spent. */
export const CountingPick = ({ name, hides, ...rest }: { name: string; hides?: boolean; value: boolean; change: (value: boolean) => void }) => (
  <Pick
    name="No meu posso gastar"
    options={[
      { value: false, label: 'Só acompanhar', note: `O que pesa é o Pix, quando eu pagar ${name}.` },
      { value: true, label: 'Contar no que posso gastar', note: `Cada compra pesa no dia dela, a partir deste ciclo. O Pix para ${name} não conta de novo.${hides ? ' O valor continua oculto, mas dá para deduzir pela diferença.' : ''}` },
    ]}
    {...rest}
  />
)
