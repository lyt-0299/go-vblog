export function shouldPoll(status) {
  return status === 'queued' || status === 'running'
}

export function isCanceled(error) {
  return error?.name === 'AbortError' || error?.name === 'CanceledError' || error?.code === 'ERR_CANCELED'
}

// createJobPoller 把定时器、AbortController 和陈旧响应保护从 Vue 组件中拆出，便于单测。
export function createJobPoller({
  fetchJob,
  delay = 2000,
  schedule = (callback, milliseconds) => window.setTimeout(callback, milliseconds),
  cancelSchedule = (timer) => window.clearTimeout(timer),
} = {}) {
  let timer
  let controller
  let generation = 0

  async function load(id, { onData, onError } = {}) {
    if (timer !== undefined) cancelSchedule(timer)
    controller?.abort()
    controller = new AbortController()
    const current = ++generation

    try {
      const item = await fetchJob(id, controller.signal)
      if (current !== generation) return
      onData?.(item)
      if (shouldPoll(item?.status)) {
        timer = schedule(() => load(id, { onData, onError }), delay)
      }
    } catch (error) {
      if (current === generation && !isCanceled(error)) onError?.(error)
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
