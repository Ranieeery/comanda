import type { Category } from '../api/client'
import { categoryIcons, Tile } from './icons'

type Icon = Category['icon']

/** The icon and the colour, which are one choice. */
export const IconField = ({ icon, change }: { icon: Icon; change: (icon: Icon) => void }) => (
  <fieldset className="chips icons">
    <legend>Ícone e cor</legend>
    {(Object.keys(categoryIcons) as Icon[]).map((value) => (
      <label key={value}>
        <input type="radio" name="icon" aria-label={categoryIcons[value].label} checked={icon === value} onChange={() => change(value)} />
        <Tile category={value} />
      </label>
    ))}
  </fieldset>
)
