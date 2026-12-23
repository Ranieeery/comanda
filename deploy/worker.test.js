import assert from 'node:assert/strict'
import { afterEach, beforeEach, test } from 'node:test'

import worker from './worker.js'

const env = { ORIGIN_HOST: 'app.run.app', PROXY_SECRET: 'secret' }
const realFetch = globalThis.fetch
let sent = []
beforeEach(() => {
  sent = []
  globalThis.fetch = async (request) => (sent.push(request), new Response('ok'))
})
afterEach(() => {
  globalThis.fetch = realFetch
})

test('sends everything to the service, with the secret and the real address of the person', async () => {
  const request = new Request('https://comanda.example.com/api/transactions?from=x', {
    method: 'POST', body: '{"a":1}', headers: { 'X-Proxy-Secret': 'forged', 'X-Client-IP': 'forged', 'CF-Connecting-IP': '203.0.113.7' },
  })
  await worker.fetch(request, env)
  const [got] = sent
  assert.equal(got.url, 'https://app.run.app/api/transactions?from=x')
  assert.equal(got.method, 'POST')
  assert.equal(got.redirect, 'manual')
  assert.equal(await got.text(), '{"a":1}')
  assert.equal(got.headers.get('X-Proxy-Secret'), 'secret')
  assert.equal(got.headers.get('X-Client-IP'), '203.0.113.7')
})

test('never sends the secret to another host', async () => {
  for (const path of ['//evil.example/x', '/\\evil.example', '/@evil.example', '/https://evil.example']) {
    await worker.fetch(new Request('https://comanda.example.com' + path), env)
  }
  assert.deepEqual(sent.map((r) => new URL(r.url).host), Array(4).fill('app.run.app'))
})

test('does not wake up the database for strangers', async () => {
  const answer = await worker.fetch(new Request('https://comanda.example.com/ready'), env)
  assert.equal(answer.status, 404)
  assert.equal(sent.length, 0)
})

test('moves to HTTPS before anything else', async () => {
  const answer = await worker.fetch(new Request('http://comanda.example.com/api/me?a=1'), env)
  assert.equal(answer.status, 308)
  assert.equal(answer.headers.get('Location'), 'https://comanda.example.com/api/me?a=1')
  assert.equal(sent.length, 0)
})
