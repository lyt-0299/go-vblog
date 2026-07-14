import test from 'node:test'
import assert from 'node:assert/strict'

import { createReleasePoller, isTransient, shouldPollRelease } from './releasePolling.js'

test('release polling follows pipeline run state instead of approval state', () => {
  assert.equal(shouldPollRelease({ release: { status: 'approved' } }), false)
  assert.equal(shouldPollRelease({ run: { status: 'queued' } }), true)
  assert.equal(shouldPollRelease({ run: { status: 'running' } }), true)
  assert.equal(shouldPollRelease({ run: { status: 'succeeded' } }), false)
  assert.equal(shouldPollRelease({ run: { status: 'failed' } }), false)
  assert.equal(shouldPollRelease({ run: { status: 'canceled' } }), false)
})

test('only temporary gateway errors are retried with bounded backoff', async () => {
  const scheduled = []
  const gatewayError = { response: { status: 504 } }
  assert.equal(isTransient(gatewayError), true)
  assert.equal(isTransient({ response: { status: 403 } }), false)
  const poller = createReleasePoller({
    fetchDetail: async () => { throw gatewayError },
    delay: 100,
    maxDelay: 150,
    schedule: (callback, delay) => {
      scheduled.push({ callback, delay })
      return scheduled.length
    },
    cancelSchedule: () => {},
  })

  await poller.load(7)
  assert.equal(scheduled[0].delay, 100)
  await scheduled[0].callback()
  assert.equal(scheduled[1].delay, 150)
  poller.stop()
})

test('poller stops at a terminal run and invalidates responses after stop', async () => {
  const scheduled = []
  const received = []
  let resolveLate
  const late = new Promise((resolve) => { resolveLate = resolve })
  let calls = 0
  const poller = createReleasePoller({
    fetchDetail: async () => {
      calls += 1
      if (calls === 1) return { run: { status: 'running' } }
      if (calls === 2) return { run: { status: 'succeeded' } }
      return late
    },
    schedule: (callback, delay) => {
      scheduled.push({ callback, delay })
      return scheduled.length
    },
    cancelSchedule: () => {},
  })

  await poller.load(7, { onData: (detail) => received.push(detail.run.status) })
  assert.equal(scheduled[0].delay, 2000)
  await scheduled[0].callback()
  assert.deepEqual(received, ['running', 'succeeded'])
  assert.equal(scheduled.length, 1)

  const pending = poller.load(7, { onData: (detail) => received.push(detail.run.status) })
  poller.stop()
  resolveLate({ run: { status: 'failed' } })
  await pending
  assert.deepEqual(received, ['running', 'succeeded'])
})
