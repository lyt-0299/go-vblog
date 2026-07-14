import test from 'node:test'
import assert from 'node:assert/strict'

import { createJobPoller, shouldPoll } from './jobPolling.js'

test('only reachable non-terminal states keep polling', () => {
  assert.equal(shouldPoll('queued'), true)
  assert.equal(shouldPoll('running'), true)
  assert.equal(shouldPoll('succeeded'), false)
  assert.equal(shouldPoll('failed'), false)
  assert.equal(shouldPoll('canceled'), false)
})

test('poller schedules after a completed request and stop aborts the next request', async () => {
  const scheduled = []
  const signals = []
  const received = []
  const poller = createJobPoller({
    fetchJob: async (_id, signal) => {
      signals.push(signal)
      return { id: 7, status: signals.length === 1 ? 'queued' : 'succeeded' }
    },
    schedule: (callback, delay) => {
      scheduled.push({ callback, delay })
      return scheduled.length
    },
    cancelSchedule: () => {},
  })

  await poller.load(7, { onData: (item) => received.push(item.status) })
  assert.deepEqual(received, ['queued'])
  assert.equal(scheduled[0].delay, 2000)
  await scheduled[0].callback()
  assert.deepEqual(received, ['queued', 'succeeded'])

  poller.stop()
  assert.equal(signals.at(-1).aborted, true)
})
