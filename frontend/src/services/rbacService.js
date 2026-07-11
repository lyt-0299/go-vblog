import { http, unwrap } from './http.js'

export async function getMyPermissions() {
  const response = await http.get('/rbac/me/permissions')
  return unwrap(response)?.codes ?? []
}

export async function listRoles() {
  return unwrap(await http.get('/rbac/roles'))
}
