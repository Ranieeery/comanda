import { execFileSync } from 'node:child_process'

export const url = 'http://localhost:8091'

const compose = (...args: string[]) =>
  execFileSync('docker', ['compose', '-p', 'comanda-e2e', ...args], {
    cwd: '..',
    env: { ...process.env, COMANDA_PORT: '8091', COMANDA_DB_PORT: '5435', GOOGLE_CLIENT_ID: '', GOOGLE_CLIENT_SECRET: '', ALLOWED_EMAILS: '' },
    stdio: ['ignore', 'ignore', 'inherit'],
  })

/** The local login has a single user, so another one enters by the database. The first one also gets
 * a name, because it shows in the invitation. */
export function addFriend(token: string) {
  const id = '01a00000-0000-7000-8000-000000000001'
  compose('exec', '-T', 'postgres', 'psql', '-q', '-U', 'comanda_owner', '-d', 'comanda', '-c', `
    UPDATE users SET name = 'Carla Nogueira' WHERE name = 'Você';
    INSERT INTO users (id, name) VALUES ('${id}', 'Ana Prado') ON CONFLICT DO NOTHING;
    INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ('${id}', sha256('${token}'), now() + interval '1 day') ON CONFLICT DO NOTHING`)
}

/** Runs the real image with an empty database, apart from the copy in daily use. */
export default function start() {
  compose('down', '-v')
  compose('up', '-d', '--build', '--wait', '--quiet-pull')
  return () => compose('down', '-v')
}
