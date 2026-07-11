import { http, unwrap } from './http.js'

let listController

export async function listHosts(params) {
  listController?.abort()
  listController = new AbortController()
  return unwrap(await http.get('/cmdb/hosts', { params, signal: listController.signal }))
}

export function cancelHostList() {
  listController?.abort()
  listController = undefined
}

export async function createHost(payload) {
  return unwrap(await http.post('/cmdb/hosts', payload))
}

export async function updateHost(id, payload) {
  return unwrap(await http.patch(`/cmdb/hosts/${id}`, payload))
}
