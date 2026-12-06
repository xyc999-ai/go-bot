import test from 'node:test'
import assert from 'node:assert/strict'
import { APIError, accountStartError, getHostStatus, openAccount } from '../renderer/src/api/controller.ts'

test('opening a stopped account checks Controller state before starting its Host', async () => {
  const original = globalThis.fetch
  const calls: { path: string; method: string }[] = []
  globalThis.fetch = async (input, options) => {
    const path = String(input)
    calls.push({ path, method: options?.method ?? 'GET' })
    assert.equal(new Headers(options?.headers).get('X-User-ID'), 'alice')
    if (path === '/v1/host') return Response.json({ status: 'stopped' })
    if (path === '/v1/host/start') return Response.json({ mainSessionId: 'stable-main' })
    throw new Error('Account lookup must not depend on a running Host: ' + path)
  }
  try {
    assert.equal((await getHostStatus('alice')).status, 'stopped')
    assert.equal((await openAccount('alice')).mainSessionId, 'stable-main')
    assert.deepEqual(calls, [{ path: '/v1/host', method: 'GET' }, { path: '/v1/host/start', method: 'POST' }])
  } finally { globalThis.fetch = original }
})

test('legacy settings errors describe the affected account without reporting a server outage', async () => {
  const original = globalThis.fetch
  globalThis.fetch = async () => Response.json({ error: 'legacy_account_settings' }, { status: 409 })
  try {
    await assert.rejects(openAccount('legacy'), error => {
      assert.ok(error instanceof APIError)
      assert.equal(error.status, 409)
      assert.equal(accountStartError(error), 'This account uses an older settings format and cannot be opened by this version. Its data has been preserved.')
      return true
    })
    assert.equal(accountStartError(new Error('private server details')), 'Could not start your Host. Try again.')
  } finally { globalThis.fetch = original }
})
