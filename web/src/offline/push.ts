/** The notifications of this browser. On iOS they only exist in the installed app. */
export const canNotify = 'PushManager' in window && 'serviceWorker' in navigator && 'Notification' in window

const registration = () => navigator.serviceWorker.getRegistration()

const bytes = (text: string) => Uint8Array.from(atob(text), (c) => c.charCodeAt(0))
const text = (buffer: ArrayBuffer | null) => btoa(String.fromCharCode(...new Uint8Array(buffer ?? new ArrayBuffer())))

const details = (s: PushSubscription) => ({ endpoint: s.endpoint, public_key: text(s.getKey('p256dh')), secret: text(s.getKey('auth')) })

/** What this browser has for the user of the key. The one of another user is thrown away. */
export async function subscription(key: string) {
  const found = await (await registration())?.pushManager.getSubscription()
  if (!found) return null
  if (text(found.options.applicationServerKey) === key) return details(found)
  await found.unsubscribe()
  return null
}

/** Asks the person first. Gives null when they, or the browser, refuse. */
export async function subscribe(key: string) {
  // Before anything else, or the browser forgets that this came from a click.
  if ((await Notification.requestPermission()) !== 'granted') return null
  const worker = await registration()
  if (!worker) throw new Error('without a service worker')
  await subscription(key)
  return details(await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(key) }))
}

export async function unsubscribe() {
  if (canNotify) await (await (await registration())?.pushManager.getSubscription())?.unsubscribe()
}
