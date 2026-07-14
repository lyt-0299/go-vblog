import test from 'node:test'
import assert from 'node:assert/strict'
import { cancelHostList, listHosts } from './cmdbService.js'
import { http } from './http.js'

test('listHosts forwards filters and aborts the previous list request', async () => {
  const originalGet = http.get
  const calls = []
  http.get = async (url, options) => {
    calls.push({ url, options })
    return { data: { code: 0, data: { items: [], total: 0 } } }
  }
  try {
    await listHosts({ keyword: 'api', page: 1 })
    const firstSignal = calls[0].options.signal
    await listHosts({ keyword: 'worker', page: 2 })

    assert.equal(calls[0].url, '/cmdb/hosts')
    assert.deepEqual(calls[1].options.params, { keyword: 'worker', page: 2 })
    assert.equal(firstSignal.aborted, true)
  } finally {
    cancelHostList()
    http.get = originalGet
  }
})
