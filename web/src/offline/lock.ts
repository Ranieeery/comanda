import { useSyncExternalStore } from 'react'

import { base64, bytes } from '../lib/bytes'

const idle = 5 * 60 * 1000 // the service waits a little more, since it hears of the use later
const key = 'comanda.open' // when it was last used. It ends with the app, so opening it again asks again

let locked = !(Date.now() - Number(sessionStorage.getItem(key)) < idle)
const listeners = new Set<() => void>()
function change(now: boolean) {
  if (now) sessionStorage.removeItem(key)
  else sessionStorage.setItem(key, String(Date.now()))
  if (locked === now) return
  locked = now
  listeners.forEach((changed) => changed())
}
/** Hides everything until the person unlocks it. Only matters when the lock is on. */
export const lockApp = () => change(true)
export const openApp = () => change(false)

export const useLocked = () =>
  useSyncExternalStore((changed) => {
    listeners.add(changed)
    return () => listeners.delete(changed)
  }, () => locked)

const cover = (on: boolean) => document.documentElement.classList.toggle('covered', on)

/** Locks after some time without use, on the screen or out of it. `beat` tells the service that it
 * is in use. Returns how to stop. */
export function watchUse(beat: () => void) {
  let told = Date.now()
  let timer = setTimeout(lockApp, idle)
  const used = () => {
    clearTimeout(timer)
    // The device may have slept, and the timer with it.
    if (Date.now() - Number(sessionStorage.getItem(key)) >= idle) return lockApp()
    openApp()
    timer = setTimeout(lockApp, idle)
    if (Date.now() - told < 60 * 1000) return
    told = Date.now()
    beat()
  }
  const seen = () => {
    used()
    // The last screen would show in the list of open apps, and for an instant when coming back.
    if (document.visibilityState === 'hidden') cover(true)
    else setTimeout(() => cover(false))
  }
  addEventListener('pointerdown', used, true)
  addEventListener('keydown', used, true)
  document.addEventListener('visibilitychange', seen)
  return () => {
    clearTimeout(timer)
    cover(false)
    removeEventListener('pointerdown', used, true)
    removeEventListener('keydown', used, true)
    document.removeEventListener('visibilitychange', seen)
  }
}

/** Whether this device can recognize the person. */
export const canLock = async () =>
  'PublicKeyCredential' in window && (await PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable().catch(() => false))

const timeout = 60_000

/** Asks for the fingerprint, the face or the code of the device, and creates a key that needs them. */
export async function createKey(challenge: string, name: string) {
  const made = (await navigator.credentials.create({
    publicKey: {
      challenge: bytes(challenge),
      rp: { name: 'Comanda' },
      // Always another ID. With the same one, the key of a second device would take the place of
      // the first in the account that syncs them, and lock the first one out.
      user: { id: crypto.getRandomValues(new Uint8Array(32)), name, displayName: name },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
      authenticatorSelection: { authenticatorAttachment: 'platform', userVerification: 'required', residentKey: 'discouraged' },
      attestation: 'none',
      timeout,
    },
  })) as PublicKeyCredential
  const response = made.response as AuthenticatorAttestationResponse
  return {
    credential: base64(made.rawId),
    public_key: base64(response.getPublicKey()),
    client_data: base64(response.clientDataJSON),
    authenticator_data: base64(response.getAuthenticatorData()),
  }
}

/** Without a challenge there is no connection, and only this device knows that it was unlocked. */
export async function askKey(credential: string, challenge: string | null) {
  const got = (await navigator.credentials.get({
    publicKey: {
      challenge: challenge ? bytes(challenge) : crypto.getRandomValues(new Uint8Array(32)),
      allowCredentials: [{ type: 'public-key', id: bytes(credential), transports: ['internal'] }],
      userVerification: 'required',
      timeout,
    },
  })) as PublicKeyCredential
  const response = got.response as AuthenticatorAssertionResponse
  return { client_data: base64(response.clientDataJSON), authenticator_data: base64(response.authenticatorData), signature: base64(response.signature) }
}
