import { Icon } from './icons'

export type Screen = 'inicio' | 'extrato' | 'parcelas' | 'ajustes' | 'importar' | 'plano' | 'saidas' | 'ciclos' | 'comandas' | 'comanda'

const parents: Partial<Record<Screen, Screen>> = { importar: 'extrato', plano: 'inicio', saidas: 'inicio', ciclos: 'inicio', comanda: 'comandas' }

export function Nav({ screen, add }: { screen: Screen; add: () => void }) {
  const link = (to: Screen, icon: 'home' | 'list' | 'bars' | 'settings' | 'tab', label: string, className?: string) => (
    <a className={className} href={`#${to}`} aria-current={(parents[screen] ?? screen) === to ? 'page' : undefined}>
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
      {link('comandas', 'tab', 'Comandas')}
      {link('parcelas', 'bars', 'Parcelas')}
      {link('ajustes', 'settings', 'Ajustes', 'wide')}
    </nav>
  )
}
