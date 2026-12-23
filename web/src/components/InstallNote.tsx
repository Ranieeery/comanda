import { closeInvitation, install, useInstall } from '../offline/install'

export const iosSteps = 'Toque em Compartilhar e depois em Adicionar à Tela de Início.'

/** Invites to install the app on the phone, until the person answers. */
export function InstallNote() {
  const { way, answered } = useInstall()
  if (answered || (way !== 'button' && way !== 'ios')) return null
  return (
    <section className="install" aria-label="Instalar o app">
      <p>
        <b>Instale o Comanda</b>
        <small>{way === 'ios' ? iosSteps : 'Abre direto da tela inicial.'}</small>
      </p>
      <div>
        <button className="link" onClick={closeInvitation}>{way === 'ios' ? 'Entendi' : 'Agora não'}</button>
        {way === 'button' && <button className="btn" onClick={install}>Instalar</button>}
      </div>
    </section>
  )
}
