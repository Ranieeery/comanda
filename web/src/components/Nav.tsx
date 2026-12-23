import { Icon } from './icons'

export type Screen = 'inicio' | 'extrato' | 'ajustes'

export function Nav({ screen, add }: { screen: Screen; add: () => void }) {
  const link = (to: Screen, icon: 'home' | 'list' | 'settings', label: string) => (
    <a href={`#${to}`} aria-current={screen === to ? 'page' : undefined}>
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
      {link('ajustes', 'settings', 'Ajustes')}
    </nav>
  )
}
