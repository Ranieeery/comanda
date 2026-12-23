import { setHidden, useHidden } from '../lib/hidden'
import { Icon } from './icons'

/** Hides every value of the app, for when someone else can see the screen. */
export function Eye() {
  const hidden = useHidden()
  return (
    <button className="icon" aria-pressed={hidden} aria-label="Esconder valores" onClick={() => setHidden(!hidden)}>
      <Icon name={hidden ? 'hidden' : 'eye'} />
    </button>
  )
}
