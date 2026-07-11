import http, { unwrap } from './http'

export async function listAuditEvents(params, signal) {
  return unwrap(await http.get('/audit/events', { params, signal }))
}
