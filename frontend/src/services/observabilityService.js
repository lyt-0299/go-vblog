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

export async function getMetricsSummary(signal) {
  const response = await fetch('/metrics', { signal, headers: { Accept: 'text/plain' } })
  if (!response.ok) throw new Error(`/metrics returned HTTP ${response.status}`)
  const text = await response.text()
  const samples = text.split('\n').filter((line) => line && !line.startsWith('#'))
  return { sample_count: samples.length }
}
