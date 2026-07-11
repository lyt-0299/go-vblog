import { reactive } from 'vue'
import { getMyPermissions } from '../services/rbacService.js'

export const accessState = reactive({ status: 'idle', codes: new Set(), error: '' })

export async function loadAccess() {
  if (accessState.status === 'loading') return
  accessState.status = 'loading'
  accessState.error = ''
  try {
    accessState.codes = new Set(await getMyPermissions())
    accessState.status = 'ready'
  } catch (error) {
    // 权限事实加载失败时保持 fail-closed，不能把“未知”当成“允许”。
    accessState.codes = new Set()
    accessState.error = error?.message || '加载权限失败'
    accessState.status = 'failed'
  }
}

export function can(permission) {
  return accessState.status === 'ready' && accessState.codes.has(permission)
}
