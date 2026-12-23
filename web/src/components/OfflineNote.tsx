import { moment } from '../lib/dates'
import { useOffline } from '../offline/connection'

/** Always on the page, because screen readers only announce what changes inside it. */
export const OfflineNote = ({ since, timezone, now }: { since: number; timezone: string; now: string }) => (
  <div role="status">
    {useOffline() && (
      <p className="offline">Sem conexão. {since > 0 ? `Mostrando os dados de ${moment(new Date(since), timezone, now)}.` : 'Você ainda pode lançar.'}</p>
    )}
  </div>
)
