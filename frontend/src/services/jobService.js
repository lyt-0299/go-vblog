import { http, unwrap } from './http.js'

let listController

export async function listJobs(params = {}) {
  listController?.abort()
  listController = new AbortController()
  return unwrap(await http.get('/jobs', { params, signal: listController.signal }))
}

export function cancelJobList() {
  listController?.abort()
  listController = undefined
}

export async function getJob(id, signal) {
  return unwrap(await http.get(`/jobs/${id}`, { signal }))
}

export async function submitJob(input) {
  return unwrap(await http.post('/jobs', input))
}
