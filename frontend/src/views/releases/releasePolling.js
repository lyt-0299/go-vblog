export function shouldPollRelease(detail) {
  return detail?.run?.status === 'queued' || detail?.run?.status === 'running'
}

export function isCanceled(error) {
  return error?.name === 'AbortError' || error?.name === 'CanceledError' || error?.code === 'ERR_CANCELED'
}

export function isTransient(error) {
  return [502, 503, 504].includes(error?.response?.status)
}

// 每次 load 都使旧 generation 失效；即使旧响应晚到，也不能覆盖当前发布详情。
export function createReleasePoller({
  fetchDetail,
  delay = 2000,
  maxDelay = 10000,
  schedule = (callback, milliseconds) => window.setTimeout(callback, milliseconds),
  cancelSchedule = (timer) => window.clearTimeout(timer),
} = {}) {
  let timer
  let controller
  let generation = 0

  async function load(id, { onData, onError } = {}, retryCount = 0) {
    if (timer !== undefined) cancelSchedule(timer)
    timer = undefined
    controller?.abort()
    controller = new AbortController()
    const current = ++generation

    try {
      const detail = await fetchDetail(id, controller.signal)
      if (current !== generation) return
      onData?.(detail)
      if (shouldPollRelease(detail)) {
        timer = schedule(() => load(id, { onData, onError }), delay)
      } else {
        timer = undefined
      }
    } catch (error) {
      if (current !== generation || isCanceled(error)) return
      onError?.(error)
      // 只有明确的暂时性网关错误才自动退避；401/403/404 等需要人工处理，立即停止。
      if (isTransient(error)) {
        const retryDelay = Math.min(delay * (2 ** retryCount), maxDelay)
        timer = schedule(() => load(id, { onData, onError }, retryCount + 1), retryDelay)
      }
    }
  }

  function stop() {
    generation += 1
    if (timer !== undefined) cancelSchedule(timer)
    timer = undefined
    controller?.abort()
    controller = undefined
  }

  return { load, stop }
}
