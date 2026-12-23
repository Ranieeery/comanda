import { Icon } from './icons'

/** The title of a screen that is reached from the home one. */
export const Back = ({ title }: { title: string }) => (
  <header className="top back">
    <a className="icon" href="#inicio" aria-label="Voltar para o início">
      <Icon name="back" />
    </a>
    <h1>{title}</h1>
  </header>
)
