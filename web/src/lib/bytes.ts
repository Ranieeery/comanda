// Bytes travel as base64 in JSON.
export const bytes = (text: string) => Uint8Array.from(atob(text), (c) => c.charCodeAt(0))
export const base64 = (buffer: ArrayBuffer | null) => btoa(String.fromCharCode(...new Uint8Array(buffer ?? new ArrayBuffer())))
