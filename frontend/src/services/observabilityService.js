import { http, unwrap } from './http.js'

async function readProbe(path, signal) {
  const response = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  const body = await response.json().catch(() => ({}))
  if (!response.ok) {
    throw new Error(body.error || `${path} returned HTTP ${response.status}`)
  }
  return body.data || body
}

export function getHealth(signal) {
  return readProbe('/healthz', signal)
}

export function getReadiness(signal) {
  return readProbe('/readyz', signal)
}

export async function getOverview(signal) {
  return unwrap(await http.get('/observability/overview', { signal }))
}

// Prometheus instant-vector values arrive as [unix_timestamp, "sample"].
// This helper keeps empty/error/invalid distinct from a real numeric zero.
export function readPanel(panel, nowUnix = Date.now() / 1000, staleAfterSeconds = 60) {
  if (!panel) return { state: 'empty' }
  if (panel.status === 'error') return { state: 'error', error: panel.error || 'unavailable' }
  if (panel.status === 'empty') return { state: 'empty' }

  const tuple = panel.data?.result?.[0]?.value
  if (!Array.isArray(tuple) || tuple.length !== 2) {
    return { state: 'error', error: 'invalid_response' }
  }
  const value = Number(tuple[1])
  if (!Number.isFinite(value)) {
    return { state: 'error', error: 'invalid_response' }
  }
  const timestamp = Number(tuple[0])
  if (!Number.isFinite(timestamp)) {
    return { state: 'error', error: 'invalid_response' }
  }
  if (
    staleAfterSeconds > 0 &&
    Number.isFinite(nowUnix) &&
    nowUnix - timestamp > staleAfterSeconds
  ) {
    return { state: 'stale', value, timestamp }
  }
  return { state: 'ready', value, timestamp }
}

export function formatPanelValue(name, value) {
  if (name.endsWith('_ratio')) return `${(value * 100).toFixed(2)}%`
  if (name.endsWith('_seconds')) return `${value.toFixed(3)} s`
  if (name.endsWith('_rate')) return `${value.toFixed(3)} /s`
  return String(Math.round(value))
}
