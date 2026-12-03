import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { mediaDocument } from '../src/spaces/documentMedia.ts'

test('Space permits local buffers and JS/WASM without admitting other network paths', () => {
  const html = mediaDocument('<html><head></head><body></body></html>', {
    baseURL: 'https://controller.example/v1/spaces/owned/assets/', query: 'userId=alice', preview: false,
  })
  const policy = html.match(/http-equiv="Content-Security-Policy" content="([^"]+)"/)![1]
  const directives = new Map(policy.split('; ').map(part => { const [name, ...values] = part.split(' '); return [name, values] }))
  const base = 'https://controller.example/v1/spaces/owned/app/alice/'
  for (const name of ['connect-src', 'media-src', 'font-src', 'worker-src']) {
    assert.ok(directives.get(name)?.includes('blob:'), name + ' must support in-memory resources')
    assert.ok(directives.get(name)?.includes('data:'), name + ' must support embedded resources')
  }
  assert.ok(directives.get('script-src')?.includes("'unsafe-eval'"))
  assert.ok(directives.get('script-src')?.includes("'wasm-unsafe-eval'"))
  assert.deepEqual(directives.get('connect-src'), ['data:', 'blob:', base])
  assert.deepEqual(directives.get('frame-src'), ["'none'"])
  assert.deepEqual(directives.get('form-action'), ["'none'"])
  assert.ok(html.includes('<base href="' + base + '">'))
})
