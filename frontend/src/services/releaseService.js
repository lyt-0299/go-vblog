import { http, unwrap } from './http.js'

let listController

export async function listReleases(params = {}) {
  listController?.abort()
  listController = new AbortController()
  return unwrap(await http.get('/releases', { params, signal: listController.signal }))
}

export function cancelReleaseList() {
  listController?.abort()
  listController = undefined
}

export async function getRelease(id, signal) {
  return unwrap(await http.get(`/releases/${id}`, { signal }))
}

export async function createRelease(input) {
  return unwrap(await http.post('/releases', input))
}

export async function decideRelease(id, input) {
  return unwrap(await http.post(`/releases/${id}/decision`, input))
}
