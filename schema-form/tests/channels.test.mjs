import test from 'node:test'
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { compile, defaults } from '../dist/core.js'
import { reactive } from 'vue'

test('Go catalog compiles as both plain and Vue reactive schemas', () => {
  const catalog = JSON.parse(execFileSync('go', ['run', '-buildvcs=false', '../cmd/payment-schema'], { encoding:'utf8' }))
  assert.ok(catalog.length >= 6)
  for (const { schema,channel } of catalog) {
    const plain = compile(schema)
    const vue = compile(reactive(schema))
    const input = defaults(schema)
    assert.ok(Object.keys(plain(input)).length > 0,channel)
    assert.deepEqual(plain(input),vue(reactive(input)))
    if (channel === 'Citic') assert.equal(input.extra.terminal_type,'11')
    if (channel === 'Chengxinfu') assert.equal(input.version,'1.0')
  }
})
