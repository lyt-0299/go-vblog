import { clearTokenPair, http, saveTokenPair, unwrap } from './http.js'

export async function login(payload) {
  // payload 是 LoginView 传入的 LoginRequest；response 是 AxiosResponse。
  const response = await http.post('/auth/login', payload)
  const data = unwrap(response)
  saveTokenPair(data)
  return data
}

export async function getProfile() {
  return unwrap(await http.get('/auth/profile'))
}

export async function logout() {
  try {
    await http.post('/auth/logout')
  } finally {
    clearTokenPair()
  }
}
