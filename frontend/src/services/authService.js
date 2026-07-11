import { requestJSON, saveAccessToken } from './http.js'

export async function login(payload) {
  const result = await requestJSON('/auth/login', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  saveAccessToken(result.access_token)
  return result
}
