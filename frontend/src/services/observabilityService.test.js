import assert from 'node:assert/strict'
import test from 'node:test'

import { formatPanelValue, readPanel } from './observabilityService.js'

test('readPanel distinguishes a real zero from an empty vector', () => {
  assert.deepEqual(
    readPanel({
      status: 'ready',
      data: { result: [{ value: [123, '0'] }] },
    }, 130),
    { state: 'ready', value: 0, timestamp: 123 },
  )
  assert.deepEqual(readPanel({ status: 'empty', data: { result: [] } }), { state: 'empty' })
})

test('readPanel keeps dependency and malformed data errors explicit', () => {
  assert.deepEqual(
    readPanel({ status: 'error', error: 'timeout' }),
    { state: 'error', error: 'timeout' },
  )
  assert.deepEqual(
    readPanel({ status: 'ready', data: { result: [{ value: [123, 'NaN'] }] } }),
    { state: 'error', error: 'invalid_response' },
  )
  assert.deepEqual(
    readPanel({ status: 'ready', data: { result: [{ value: ['bad-time', '1'] }] } }),
    { state: 'error', error: 'invalid_response' },
  )
})

test('readPanel marks an old but valid sample as stale without replacing its value', () => {
  assert.deepEqual(
    readPanel({ status: 'ready', data: { result: [{ value: [100, '2.5'] }] } }, 200),
    { state: 'stale', value: 2.5, timestamp: 100 },
  )
})

test('formatPanelValue keeps units in the presentation boundary', () => {
  assert.equal(formatPanelValue('vblog_http_error_ratio', 0.051), '5.10%')
  assert.equal(formatPanelValue('vblog_http_p95_seconds', 0.1234), '0.123 s')
  assert.equal(formatPanelValue('pipeline_run_failure_rate', 0.25), '0.250 /s')
})
