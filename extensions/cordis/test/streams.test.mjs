import test from 'node:test'
import assert from 'node:assert/strict'
import { HostRuntime } from '../src/host-runtime.mjs'

test('live publishers never await a response and coalesce pending observations', async t => {
  const messages = []
  let stream, release
  const blocked = new Promise(resolve => { release = resolve })
  const runtime = await HostRuntime.create({ directory: '/unused',
    loadPackage: async () => ({ module: { inject: ['host'], async apply(ctx) {
      stream = await ctx.host.streams.register({ name: 'preview' })
    } } }),
    call: async method => method === 'contribution.register' ? { id: 'preview' } : null,
    notify: async (method, params) => {
      messages.push({ method, ...params })
      if (messages.length === 1) await blocked
    },
  })
  t.after(() => runtime.close())
  await runtime.apply({ instances: [{ id: 'visual', package: 'fixture', enabled: true }] })
  assert.equal(stream.publish({ type: 'added' }), undefined)
  stream.publish({ type: 'frame', value: 1 }, { replaceKey: 'frame' })
  stream.publish({ type: 'command' })
  stream.publish({ type: 'frame', value: 2 }, { replaceKey: 'frame' })
  assert.equal(messages.length, 1)
  release()
  await new Promise(resolve => setImmediate(resolve))
  assert.deepEqual(messages.map(row => row.message), [
    { type: 'added' }, { type: 'command' }, { type: 'frame', value: 2 },
  ])
  assert.equal(messages.every(row => row.method === 'stream.publish' && row.owner === 'visual' && row.registrationId === 'preview'), true)
  await stream.dispose()
  stream.publish({ type: 'late' })
  assert.equal(messages.length, 3)
})
