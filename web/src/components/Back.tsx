import type { ReactNode } from 'react'

import { Icon } from './icons'

const places = { inicio: 'o início', comandas: 'as comandas', metas: 'as metas' }

type Props = { title: string; to?: keyof typeof places; children?: ReactNode }

/** The title of a screen that is reached from another one. */
export const Back = ({ title, to = 'inicio', children }: Props) => (
  <header className="top back">
    <a className="icon" href={`#${to}`} aria-label={`Voltar para ${places[to]}`}>
      <Icon name="back" />
    </a>
    <h1>{title}</h1>
    {children}
  </header>
)
