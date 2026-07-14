import test from 'node:test'
import assert from 'node:assert/strict'

import { cancelJobList, getJob, listJobs, submitJob } from './jobService.js'
import { http } from './http.js'

test('job service uses the Vblog proxy contract and cancels stale lists', async () => {
  const originalGet = http.get
  const originalPost = http.post
  const calls = []
  http.get = async (url, options) => {
    calls.push({ method: 'GET', url, options })
    return { data: { code: 0, data: url === '/jobs' ? { items: [] } : { id: 9 } } }
  }
  http.post = async (url, body) => {
    calls.push({ method: 'POST', url, body })
    return { data: { code: 0, data: { id: 10 } } }
  }
  try {
    await listJobs({ status: 'running', page: 1 })
    const staleSignal = calls[0].options.signal
    await listJobs({ status: 'failed', page: 2 })
    await getJob(9)
    await submitJob({ kind: 'node.snapshot', node_id: 3 })

    assert.equal(staleSignal.aborted, true)
    assert.deepEqual(calls[1].options.params, { status: 'failed', page: 2 })
    assert.equal(calls[2].url, '/jobs/9')
    assert.deepEqual(calls[3], {
      method: 'POST', url: '/jobs', body: { kind: 'node.snapshot', node_id: 3 },
    })
  } finally {
    cancelJobList()
    http.get = originalGet
    http.post = originalPost
  }
})
