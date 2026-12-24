import type { Category } from '../api/client'

const paths = {
  home: 'M4 11l8-7 8 7v9h-5v-6H9v6H4z',
  list: 'M4 6h16M4 12h16M4 18h10',
  tab: 'M6 3h12v18l-3-2-3 2-3-2-3 2zM9.500 8h5M9.500 12h5',
  settings: 'M4 8h9M17 8h3M4 16h3M11 16h9M15 5.500v5M9 13.500v5',
  bars: 'M4 20V5h4v15M10 20V9h4v11M16 20v-6h4v6M3 20h18',
  add: 'M12 5v14M5 12h14',
  check: 'M5 12.500l4.500 4.500L19 7.500',
  target: 'M12 3.500a8.500 8.500 0 1 0 0 17 8.500 8.500 0 0 0 0-17M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8M12 12h.01',
  close: 'M6 6l12 12M18 6L6 18',
  back: 'M15 5l-7 7 7 7',
  forward: 'M9 5l7 7-7 7',
  down: 'M6 9l6 6 6-6',
  up: 'M6 15l6-6 6 6',
  eye: 'M2.500 12S6 5.500 12 5.500 21.500 12 21.500 12 18 18.500 12 18.500 2.500 12 2.500 12zM12 9.200a2.800 2.800 0 1 0 0 5.600 2.800 2.800 0 0 0 0-5.600',
  hidden: 'M4 4l16 16M9.500 5.900A9 9 0 0 1 12 5.500c6 0 9.500 6.500 9.500 6.500a17 17 0 0 1-3 3.700M6 7.800A16 16 0 0 0 2.500 12S6 18.500 12 18.500a9 9 0 0 0 3.500-.7',
  calendar: 'M4 6h16v14H4zM4 10.500h16M8 3.500v4M16 3.500v4',
  history: 'M4 12a8 8 0 1 0 2.500-5.800L4 8.500M4 4v4.500h4.500M12 8v4.500l3 2',
  bank: 'M4 9.500L12 4l8 5.500zM6 12v5M10 12v5M14 12v5M18 12v5M4 20h16',
  swap: 'M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4',
}
type Name = keyof typeof paths

const Svg = ({ path, size }: { path: string; size: number }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d={path} />
  </svg>
)

export const Icon = ({ name, size = 24 }: { name: Name; size?: number }) => <Svg path={paths[name]} size={size} />

/** What the user can choose for a category: the drawing, its name, and the hue that goes with it. */
export const categoryIcons: Record<Category['icon'], { label: string; hue?: number; path: string }> = {
  tag: { label: 'Etiqueta', path: 'M4 4h8l8 8-8 8-8-8zM8.500 8.500h.01' },
  cart: { label: 'Carrinho', hue: 150, path: 'M3 5h2.500l2 10h9.500l2-7H6.300M9 19.500h.01M16 19.500h.01' },
  food: { label: 'Talheres', hue: 55, path: 'M7 4v16M4.500 4v5a2.500 2.500 0 0 0 5 0V4M17 20V4c-2.500 1-3.500 4-3.500 8H17' },
  cup: { label: 'Xícara', hue: 65, path: 'M5 9h12v6a4 4 0 0 1-4 4H9a4 4 0 0 1-4-4zM17 10.500h1.500a2.200 2.200 0 0 1 0 4.500H17M9 3.500v2.500M13 3.500v2.500' },
  home: { label: 'Casa', hue: 200, path: 'M4 11l8-7 8 7v9H4zM10 20v-5h4v5' },
  bolt: { label: 'Raio', hue: 90, path: 'M13 3L5 13.500h6L10.500 21 19 10h-6z' },
  tool: { label: 'Ferramenta', hue: 40, path: 'M20 7.500a4.800 4.800 0 0 1-6.500 4.500L7 18.500 5.500 17 12 10.500A4.800 4.800 0 0 1 16.500 4L14 6.500 17.500 10z' },
  car: { label: 'Carro', hue: 245, path: 'M5 16V9l2-4h10l2 4v7zM5 11.500h14M7.500 19v-3M16.500 19v-3' },
  plane: { label: 'Avião', hue: 225, path: 'M20.500 3.500L3.500 10l6.500 3.500L14 20.500zM10 13.500l4-4' },
  bag: { label: 'Sacola', hue: 350, path: 'M6 8h12l1 12H5zM9 8a3 3 0 0 1 6 0' },
  gift: { label: 'Presente', hue: 330, path: 'M4 9h16v4H4zM5.500 13v7h13v-7M12 9v11M12 9C9 9 7 7.500 8 5.500S11.500 5 12 9c.5-4 3-5.500 4-3.500S15 9 12 9' },
  heart: { label: 'Coração', hue: 22, path: 'M12 20S4 15 4 9.500A4.300 4.300 0 0 1 12 7a4.300 4.300 0 0 1 8 2.500C20 15 12 20 12 20z' },
  dumbbell: { label: 'Halter', hue: 10, path: 'M4 10v4M7 7v10M17 7v10M20 10v4M7 12h10' },
  pet: { label: 'Pata', hue: 75, path: 'M12 12.500c-2.500 0-5 3-5 5 0 1.500 1.200 2 2.500 2s1.500-.5 2.500-.5 1.200.5 2.500.5 2.500-.5 2.500-2c0-2-2.500-5-5-5zM5.500 10.500v1M9.500 6v1.500M14.500 6v1.500M18.500 10.500v1' },
  ticket: { label: 'Ingresso', hue: 305, path: 'M4 8a2 2 0 0 0 0-3h16v5a2 2 0 0 0 0 4v5H4v-5a2 2 0 0 0 0-4zM14 5v14' },
  game: { label: 'Jogo', hue: 290, path: 'M8 7h8a5 5 0 0 1 5 5c0 5-3 6-5 3H8c-2 3-5 2-5-3a5 5 0 0 1 5-5zM8 9.500v4M6 11.500h4M16.500 11.500h.01' },
  repeat: { label: 'Repetição', hue: 275, path: 'M4 12a8 8 0 0 1 14-5.300L20 9M20 4v5h-5M20 12a8 8 0 0 1-14 5.300L4 15M4 20v-5h5' },
  phone: { label: 'Celular', hue: 260, path: 'M7 3h10v18H7zM11 17.500h2' },
  school: { label: 'Capelo', hue: 110, path: 'M2.500 9L12 5l9.500 4L12 13zM6.500 11v5c3 2.500 8 2.500 11 0v-5' },
  money: { label: 'Dinheiro', hue: 165, path: 'M3 6.500h18v11H3zM12 9.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5M6 12h.01M18 12h.01' },
}

/** The square before a row, with the icon and the colour of a category, or a plain one. The words
 * beside it say the same, so screen readers skip it. */
export function Tile({ category, icon }: { category?: Category['icon']; icon?: Name }) {
  // An icon that a newer version of the service knows, and this app still does not.
  const { hue, path } = icon ? { hue: undefined, path: paths[icon] } : (categoryIcons[category ?? 'tag'] ?? categoryIcons.tag)
  return (
    <span className={hue === undefined ? 'tile' : 'tile tint'} style={hue === undefined ? undefined : ({ '--hue': hue } as object)} aria-hidden="true">
      <Svg path={path} size={20} />
    </span>
  )
}
