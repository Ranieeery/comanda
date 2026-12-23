import { type FormEvent, type ReactNode, useEffect, useId, useRef } from 'react'

import { Icon } from './icons'

type Props = { title: string; busy: boolean; close: () => void; submit: () => void; children: ReactNode }

/** A modal form. A click outside does not close it, so nothing typed is lost by accident. */
export function Dialog({ title, busy, close, submit, children }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const opener = useRef<Element>(null)
  const id = useId()
  useEffect(() => {
    opener.current ??= document.activeElement
    if (!dialog.current!.open) dialog.current!.showModal()
    dialog.current!.querySelector<HTMLElement>('[data-focus]')?.focus()
    return () => {
      // Goes back to where the person was, or to the undo button when that row was deleted.
      const back = opener.current?.isConnected ? opener.current : document.querySelector('.toast button') ?? document.querySelector('main')
      if (back instanceof HTMLElement) back.focus()
    }
  }, [])
  return (
    <dialog ref={dialog} aria-labelledby={id} onClose={close} onCancel={(event) => busy && event.preventDefault()}>
      <form
        noValidate
        onSubmit={(event: FormEvent) => {
          event.preventDefault()
          submit()
        }}
      >
        <header className="top">
          <h1 id={id}>{title}</h1>
          <button type="button" className="icon" aria-label="Fechar" disabled={busy} onClick={close}>
            <Icon name="close" />
          </button>
        </header>
        {children}
      </form>
    </dialog>
  )
}

export const Problem = ({ text }: { text: string }) => (
  <p className="error" role="alert">
    {text}
  </p>
)
