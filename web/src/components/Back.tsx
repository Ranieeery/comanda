import type { ReactNode } from 'react'

import { Icon } from './icons'

type Props = { title: string; to?: 'inicio' | 'comandas'; children?: ReactNode }

/** The title of a screen that is reached from another one. */
export const Back = ({ title, to = 'inicio', children }: Props) => (
  <header className="top back">
    <a className="icon" href={`#${to}`} aria-label={to === 'inicio' ? 'Voltar para o início' : 'Voltar para as comandas'}>
      <Icon name="back" />
    </a>
    <h1>{title}</h1>
    {children}
  </header>
)
