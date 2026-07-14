import test from 'node:test'
import assert from 'node:assert/strict'
import { cancelAuditEventList, listAuditEvents } from './auditService.js'
import { http } from './http.js'

test('listAuditEvents forwards filters and cancels the stale request', async () => {
  const originalGet = http.get
  const calls = []
  http.get = async (url, options) => {
    calls.push({ url, options })
    return { data: { code: 0, data: { items: [], total: 0 } } }
  }
  try {
    await listAuditEvents({ actor_id: 7, page: 1 })
    const firstSignal = calls[0].options.signal
    await listAuditEvents({ action: 'POST /api/v1/cmdb/hosts', page: 2 })

    assert.equal(calls[0].url, '/audit/events')
    assert.equal(firstSignal.aborted, true)
    assert.deepEqual(calls[1].options.params, { action: 'POST /api/v1/cmdb/hosts', page: 2 })
  } finally {
    cancelAuditEventList()
    http.get = originalGet
  }
})
