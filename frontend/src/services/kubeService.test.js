import test from 'node:test'
import assert from 'node:assert/strict'

import { cancelDeploymentList, listDeployments, updateDeploymentImage } from './kubeService.js'
import { http } from './http.js'

test('kubernetes service uses proxy paths, opaque tokens, and stale-list cancellation', async () => {
  const originalGet = http.get
  const originalPatch = http.patch
  const calls = []
  http.get = async (url, options) => {
    calls.push({ method: 'GET', url, options })
    return { data: { code: 0, data: { items: [], continue: 'next' } } }
  }
  http.patch = async (url, body) => {
    calls.push({ method: 'PATCH', url, body })
    return { data: { code: 0, data: { changed: true } } }
  }
  try {
    await listDeployments('test', { label_selector: 'app=api', limit: 20 })
    const staleSignal = calls[0].options.signal
    await listDeployments('test', { continue: 'opaque/token+value', limit: 20 })
    await updateDeploymentImage('test', 'api/v2', { container: 'api', image: 'example/api:v2' })

    assert.equal(staleSignal.aborted, true)
    assert.equal(calls[0].url, '/kube/namespaces/test/deployments')
    assert.deepEqual(calls[1].options.params, { continue: 'opaque/token+value', limit: 20 })
    assert.deepEqual(calls[2], {
      method: 'PATCH',
      url: '/kube/namespaces/test/deployments/api%2Fv2/image',
      body: { container: 'api', image: 'example/api:v2' },
    })
  } finally {
    cancelDeploymentList()
    http.get = originalGet
    http.patch = originalPatch
  }
})
