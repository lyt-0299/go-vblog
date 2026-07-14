import assert from 'node:assert/strict'
import test from 'node:test'

import { nextTick, ref } from 'vue'

import { createPermissionDirective } from './permission.js'

test('permission directive follows both access state and binding changes', async () => {
  const allowedCode = ref('rbac:role:list')
  const directive = createPermissionDirective((code) => code === allowedCode.value)
  const element = {}

  directive.mounted(element, { value: 'rbac:role:list' })
  assert.equal(element.hidden, false)

  allowedCode.value = 'rbac:role:create'
  await nextTick()
  assert.equal(element.hidden, true)

  directive.updated(element, { value: 'rbac:role:create' })
  await nextTick()
  assert.equal(element.hidden, false)

  directive.unmounted(element)
  allowedCode.value = 'rbac:role:list'
  await nextTick()
  assert.equal(element.hidden, false, 'unmounted directive must stop touching its old element')
})
