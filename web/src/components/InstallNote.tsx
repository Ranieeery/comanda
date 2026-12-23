import { useState } from 'react'

import { closeInvitation, install, useInstall } from '../offline/install'
import { Dialog } from './Dialog'
import { Icon } from './icons'

export const iosSteps = 'Toque em Compartilhar e depois em Adicionar à Tela de Início.'

/** Invites to install the app, over any screen, until the person answers. */
export function InstallNote() {
  const { way, inviting } = useInstall()
  const [explaining, setExplaining] = useState(false)
  return (
    <>
      {inviting && (
        <section className="install" aria-label="Instalar o app">
          <img src="/icon-192.png" alt="" width="40" height="40" />
          <p>
            <b>Instalar o Comanda</b>
            <small>Abre direto da tela inicial.</small>
          </p>
          <button className="btn" onClick={() => void install().then((asked) => setExplaining(!asked))}>Instalar</button>
          <button className="icon" aria-label="Agora não" onClick={closeInvitation}>
            <Icon name="close" />
          </button>
        </section>
      )}
      {explaining && (
        <Dialog title="Instalar o Comanda" busy={false} close={() => setExplaining(false)} submit={() => (closeInvitation(), setExplaining(false))}>
          <ol className="steps">
            <li>{way === 'ios' ? 'Toque em Compartilhar, na barra do navegador.' : 'Abra o menu do navegador, nos três pontos ou traços.'}</li>
            <li>{way === 'ios' ? 'Escolha Adicionar à Tela de Início.' : 'Escolha Instalar app ou Adicionar à tela inicial.'}</li>
            <li>Abra o Comanda pelo ícone novo.</li>
          </ol>
          {way === 'menu' && <p className="soft">Se essas opções não aparecem, ele já pode estar instalado. Procure o ícone amarelo no celular.</p>}
          <button className="btn">Entendi</button>
        </Dialog>
      )}
    </>
  )
}
