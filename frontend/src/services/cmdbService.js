import http, { unwrap } from './http'

export async function listHosts(params, signal) {
  return unwrap(await http.get('/cmdb/hosts', { params, signal }))
}

export async function createHost(payload) {
  return unwrap(await http.post('/cmdb/hosts', payload))
}

export async function updateHost(id, payload) {
  return unwrap(await http.patch(`/cmdb/hosts/${id}`, payload))
}
