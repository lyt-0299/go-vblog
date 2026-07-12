import axios from 'axios'

const TOKEN_KEY = 'stage07_access_token'

const api = axios.create({
  // api 是长生命周期 AxiosInstance；所有业务请求共享 baseURL、timeout 和 Header。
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

export async function requestJSON(path, options = {}) {
  const controller = new AbortController()
  const timeoutID = window.setTimeout(() => controller.abort(), 10000)
  const token = getAccessToken()

  try {
    const response = await api.request({
      url: path,
      ...options,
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
      throw new Error('请求超过 10 秒，已取消')
    }
    const body = error.response?.data
    if (body) {
      const apiError = new Error(body.message || '请求失败')
      apiError.status = error.response.status || 0
      apiError.requestID = body.request_id || ''
      throw apiError
    }
    throw error
  } finally {
    window.clearTimeout(timeoutID)
  }
}

export function login(username, password) {
  return requestJSON('/auth/login', {
    method: 'POST',
    data: { username, password },
  })
}

export function buildBlogQuery(filter = {}) {
  const params = new URLSearchParams({ page: '1', page_size: '20' })
  if (filter.keyword) params.set('keyword', filter.keyword)
  if (filter.status) params.set('status', filter.status)
  return params.toString()
}

export function listBlogs(filter = {}) {
  return requestJSON('/blogs?' + buildBlogQuery(filter))
}
