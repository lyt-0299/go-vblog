import { http, unwrap } from './http.js'

let listController

export async function listAuditEvents(params) {
  listController?.abort()
  listController = new AbortController()
  return unwrap(await http.get('/audit/events', { params, signal: listController.signal }))
}

export function cancelAuditEventList() {
  listController?.abort()
  listController = undefined
}
