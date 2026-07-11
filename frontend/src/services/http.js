import axios from 'axios'

const TOKEN_KEY = 'stage08_access_token'

const http = axios.create({
  baseURL: '/api/v1',
  timeout: 10000,
  headers: {
    Accept: 'application/json',
    'Content-Type': 'application/json',
  },
})

export function getAccessToken() {
  return sessionStorage.getItem(TOKEN_KEY)
}

export function saveAccessToken(token) {
  sessionStorage.setItem(TOKEN_KEY, token)
}

export function clearAccessToken() {
  sessionStorage.removeItem(TOKEN_KEY)
}

export async function requestJSON(path, options = {}) {
  const controller = options.controller || new AbortController()
  const token = getAccessToken()

  try {
    const response = await http.request({
      url: path,
      ...options,
      controller: undefined,
      signal: controller.signal,
      headers: {
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
        ...options.headers,
      },
    })

    const body = response.data
    if (body.code !== 0) {
      const error = new Error(body.message || '请求失败')
      error.status = response.status || 0
      error.requestID = body.request_id || ''
      throw error
    }
    return body.data
  } catch (error) {
    if (error.code === 'ERR_CANCELED' || error.code === 'ECONNABORTED') {
      throw new Error('请求超时或页面已切换')
    }
    const body = error.response?.data
    if (body) {
      const apiError = new Error(body.message || '请求失败')
      apiError.status = error.response.status || 0
      apiError.requestID = body.request_id || ''
      throw apiError
    }
    throw error
  }
}
