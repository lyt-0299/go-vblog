import test from 'node:test'
import assert from 'node:assert/strict'

import {
  cancelReleaseList,
  createRelease,
  decideRelease,
  getRelease,
  listReleases,
} from './releaseService.js'
import { http } from './http.js'

test('release service follows the Vblog management contract and cancels stale lists', async () => {
  const originalGet = http.get
  const originalPost = http.post
  const calls = []
  http.get = async (url, options) => {
    calls.push({ method: 'GET', url, options })
    return { data: { code: 0, data: url === '/releases' ? { items: [] } : { release: { id: 9 } } } }
  }
  http.post = async (url, body) => {
    calls.push({ method: 'POST', url, body })
    return { data: { code: 0, data: url === '/releases' ? { id: 10 } : { release: { id: 9 } } } }
  }
  try {
    await listReleases({ status: 'approved', page: 1 })
    const staleSignal = calls[0].options.signal
    await listReleases({ status: 'submitted', page: 2 })
    await getRelease(9)
    await createRelease({ application_id: 1, environment: 'prod' })
    await decideRelease(9, { decision: 'approve', comment: 'ship it' })

    assert.equal(staleSignal.aborted, true)
    assert.deepEqual(calls[1].options.params, { status: 'submitted', page: 2 })
    assert.equal(calls[2].url, '/releases/9')
    assert.deepEqual(calls[3], {
      method: 'POST', url: '/releases', body: { application_id: 1, environment: 'prod' },
    })
    assert.deepEqual(calls[4], {
      method: 'POST', url: '/releases/9/decision', body: { decision: 'approve', comment: 'ship it' },
    })
  } finally {
    cancelReleaseList()
    http.get = originalGet
    http.post = originalPost
  }
})
