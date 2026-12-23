import { execFileSync } from 'node:child_process'

export const url = 'http://localhost:8091'

const compose = (...args: string[]) =>
  execFileSync('docker', ['compose', '-p', 'comanda-e2e', ...args], {
    cwd: '..',
    env: { ...process.env, COMANDA_PORT: '8091', COMANDA_DB_PORT: '5435', GOOGLE_CLIENT_ID: '', GOOGLE_CLIENT_SECRET: '', ALLOWED_EMAILS: '' },
    stdio: ['ignore', 'ignore', 'inherit'],
  })

/** Runs the real image with an empty database, apart from the copy in daily use. */
export default function start() {
  compose('down', '-v')
  compose('up', '-d', '--build', '--wait', '--quiet-pull')
  return () => compose('down', '-v')
}
