import { Icon } from './icons'

export type Screen = 'inicio' | 'extrato' | 'parcelas' | 'ajustes' | 'importar'

export function Nav({ screen, add }: { screen: Screen; add: () => void }) {
  const link = (to: Screen, icon: 'home' | 'list' | 'bars' | 'settings', label: string) => (
    <a href={`#${to}`} aria-current={screen === to || (screen === 'importar' && to === 'extrato') ? 'page' : undefined}>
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
