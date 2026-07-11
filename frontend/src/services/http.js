const API_BASE_URL = '/api/v1'
const TOKEN_KEY = 'stage08_access_token'

export function getAccessToken() {
  return sessionStorage.getItem(TOKEN_KEY)
}

export function saveAccessToken(token) {
  sessionStorage.setItem(TOKEN_KEY, token)
}

export async function requestJSON(path, options = {}) {
  const controller = options.controller || new AbortController()
  const timeoutID = window.setTimeout(() => controller.abort(), 10000)
  const token = getAccessToken()

  try {
    const response = await fetch(API_BASE_URL + path, {
      ...options,
      controller: undefined,
      signal: controller.signal,
      headers: {
        Accept: 'application/json',
        'Content-Type': 'application/json',
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
        ...options.headers,
      },
    })
    const body = await response.json()
    if (!response.ok || body.code !== 0) {
      const error = new Error(body.message || '请求失败')
      error.status = response.status
      error.requestID = body.request_id || ''
      throw error
    }
    return body.data
  } catch (error) {
    if (error.name === 'AbortError') throw new Error('请求超时或页面已切换')
    throw error
  } finally {
    window.clearTimeout(timeoutID)
  }
}
