import { http, unwrap } from './http.js'

export async function getRun(id, signal) {
  return unwrap(await http.get(`/jobs/runs/${id}`, { signal }))
}

export async function getRunLogs(id, afterSeq = 0, signal) {
  return unwrap(await http.get(`/jobs/runs/${id}/logs`, {
    params: { after_seq: afterSeq },
    signal,
  }))
}

export async function cancelRun(id) {
  return unwrap(await http.post(`/jobs/runs/${id}/cancel`))
}
