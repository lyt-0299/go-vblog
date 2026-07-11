const API_BASE_URL = '/api/v1'
const TOKEN_KEY = 'stage07_access_token'

export function getAccessToken() {
  return sessionStorage.getItem(TOKEN_KEY)
}

export function saveAccessToken(token) {
  sessionStorage.setItem(TOKEN_KEY, token)
}

export async function requestJSON(path, options = {}) {
  const controller = new AbortController()
  const timeoutID = window.setTimeout(() => controller.abort(), 10000)
  const token = getAccessToken()

  try {
    const response = await fetch(API_BASE_URL + path, {
      ...options,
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
    if (error.name === 'AbortError') throw new Error('请求超过 10 秒，已取消')
    throw error
  } finally {
    window.clearTimeout(timeoutID)
  }
}

export function login(username, password) {
  return requestJSON('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  })
}

export function listBlogs(filter = {}) {
  const params = new URLSearchParams({ page: '1', page_size: '20' })
  if (filter.keyword) params.set('keyword', filter.keyword)
  if (filter.status) params.set('status', filter.status)
  return requestJSON('/blogs?' + params.toString())
}
