import { useEffect, useState } from 'react'

export type ToastMessage = { text: string; undo?: () => void; action?: string }

/** Always on the page, even empty: screen readers only announce what changes inside it. */
export function Toast({ message, close }: { message: ToastMessage | null; close: () => void }) {
  const [held, setHeld] = useState(false)
  useEffect(() => {
    if (!message || held) return
    const timer = setTimeout(close, message.undo ? 10_000 : 5_000)
    return () => clearTimeout(timer)
  }, [message, close, held])
  return (
    <div className="toast-area" role="status">
      {message && <Message message={message} close={close} hold={setHeld} />}
    </div>
  )
}

function Message({ message, close, hold }: { message: ToastMessage; close: () => void; hold: (held: boolean) => void }) {
  useEffect(() => () => hold(false), [hold])
  return (
    <div className="toast" onPointerEnter={() => hold(true)} onPointerLeave={() => hold(false)} onFocus={() => hold(true)} onBlur={() => hold(false)}>
      <span>{message.text}</span>
      {message.undo && (
        <button
          onClick={() => {
            close()
            message.undo!()
          }}
        >
          {message.action ?? 'Desfazer'}
        </button>
      )}
    </div>
  )
}
