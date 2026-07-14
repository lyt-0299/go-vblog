import test from 'node:test'
import assert from 'node:assert/strict'
import { createAccessController } from './access.js'

function deferred() {
  let resolve
  let reject
  const promise = new Promise((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

test('concurrent loads share one permission request', async () => {
  const pending = deferred()
  let calls = 0
  const access = createAccessController({
    fetchPermissions: () => {
      calls += 1
      return pending.promise
    },
  })

  const first = access.load()
  const second = access.load()
  assert.equal(first, second)
  assert.equal(calls, 0, 'fetch starts in a microtask')

  pending.resolve(['rbac:role:list'])
  await first
  assert.equal(calls, 1)
  assert.equal(access.state.status, 'ready')
  assert.equal(access.can('rbac:role:list'), true)
})

test('ready access state is reused until a forced refresh', async () => {
  let calls = 0
  const access = createAccessController({
    fetchPermissions: async () => {
      calls += 1
      return ['rbac:role:list']
    },
  })

  await access.load()
  await access.load()
  assert.equal(calls, 1)

  await access.load({ force: true })
  assert.equal(calls, 2)
})

test('reset prevents a stale response from restoring old account permissions', async () => {
  const pending = deferred()
  const access = createAccessController({ fetchPermissions: () => pending.promise })

  const request = access.load()
  access.reset()
  pending.resolve(['rbac:role:grant'])
  await request

  assert.equal(access.state.status, 'idle')
  assert.deepEqual([...access.state.codes], [])
  assert.equal(access.can('rbac:role:grant'), false)
})

test('permission failure is fail-closed and keeps diagnostic fields', async () => {
  const access = createAccessController({
    fetchPermissions: async () => {
      throw new Error('upstream failed')
    },
    mapError: () => ({ status: 503, message: '权限依赖不可用', requestID: 'request-7' }),
  })

  await access.load()
  assert.equal(access.state.status, 'failed')
  assert.equal(access.state.httpStatus, 503)
  assert.equal(access.state.requestID, 'request-7')
  assert.equal(access.state.error, '权限依赖不可用')
  assert.equal(access.can('rbac:role:list'), false)
})

test('older forced request cannot overwrite the newer result', async () => {
  const first = deferred()
  const second = deferred()
  let calls = 0
  const access = createAccessController({
    fetchPermissions: () => (calls++ === 0 ? first.promise : second.promise),
  })

  const oldRequest = access.load()
  await Promise.resolve()
  const newRequest = access.load({ force: true })
  await Promise.resolve()

  second.resolve(['rbac:role:list'])
  await newRequest
  first.resolve(['rbac:role:grant'])
  await oldRequest

  assert.deepEqual([...access.state.codes], ['rbac:role:list'])
})
