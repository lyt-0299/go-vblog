import { reactive } from 'vue'
import { getMyPermissions } from '../services/rbacService.js'
import { getErrorInfo } from '../services/http.js'

// createAccessController 把权限状态机与 Vue 页面分开。
// 生产使用默认 HTTP 依赖；Node 单测注入 fake Promise，不需要启动浏览器。
export function createAccessController({
  fetchPermissions = getMyPermissions,
  mapError = getErrorInfo,
} = {}) {
  const state = reactive({
    status: 'idle',
    codes: new Set(),
    error: '',
    requestID: '',
    httpStatus: 0,
  })

  let loadingPromise = null
  let requestGeneration = 0

  function load({ force = false } = {}) {
    // 多个组件同时加载权限时共享同一个 Promise，让每个 await 都等待真实请求结束。
    if (loadingPromise && !force) return loadingPromise
    // Router 已取得可信快照时，Layout 再次初始化不应重复请求。
    if (state.status === 'ready' && !force) return Promise.resolve()

    const generation = ++requestGeneration
    state.status = 'loading'
    state.error = ''
    state.requestID = ''
    state.httpStatus = 0

    const request = Promise.resolve()
      .then(() => fetchPermissions())
      .then((codes) => {
        // 登出或强制刷新会提升 generation；旧响应晚到时不得覆盖新会话。
        if (generation !== requestGeneration) return
        state.codes = new Set(codes)
        state.status = 'ready'
      })
      .catch((error) => {
        if (generation !== requestGeneration) return
        const info = mapError(error)
        // 权限事实未知时清空集合并 fail-closed，同时保留 request_id 供联查后端日志。
        state.codes = new Set()
        state.error = info.message || '加载权限失败'
        state.requestID = info.requestID || ''
        state.httpStatus = info.status || 0
        state.status = 'failed'
      })
      .finally(() => {
        // 只有当前请求能清空锁；较旧的 force 请求结束时不能影响较新请求。
        if (loadingPromise === request) loadingPromise = null
      })

    loadingPromise = request
    return request
  }

  function reset() {
    // 提升版本让仍在飞行的旧请求失效；无需等待网络请求返回。
    requestGeneration += 1
    loadingPromise = null
    state.status = 'idle'
    state.codes = new Set()
    state.error = ''
    state.requestID = ''
    state.httpStatus = 0
  }

  function has(permission) {
    return state.status === 'ready' && state.codes.has(permission)
  }

  return { state, load, reset, can: has }
}

const controller = createAccessController()

export const accessState = controller.state
export const loadAccess = controller.load
export const resetAccess = controller.reset
export const can = controller.can
