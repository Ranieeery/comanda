import { Icon } from './icons'

export type Screen = 'inicio' | 'extrato' | 'parcelas' | 'ajustes' | 'importar' | 'plano' | 'saidas' | 'ciclos'

const parents: Partial<Record<Screen, Screen>> = { importar: 'extrato', plano: 'inicio', saidas: 'inicio', ciclos: 'inicio' }

export function Nav({ screen, add }: { screen: Screen; add: () => void }) {
  const link = (to: Screen, icon: 'home' | 'list' | 'bars' | 'settings', label: string) => (
    <a href={`#${to}`} aria-current={(parents[screen] ?? screen) === to ? 'page' : undefined}>
      <Icon name={icon} />
      {label}
    </a>
  )
  return (
    <nav aria-label="Principal">
      <span className="brand">Comanda</span>
      {link('inicio', 'home', 'Início')}
      {link('extrato', 'list', 'Extrato')}
      <button className="add" onClick={add}>
        <Icon name="add" />
        Lançar
      </button>
      {link('parcelas', 'bars', 'Parcelas')}
      {link('ajustes', 'settings', 'Ajustes')}
    </nav>
  )
}
