import axios from 'axios'

const ACCESS_TOKEN_KEY = 'access_token'
const REFRESH_TOKEN_KEY = 'refresh_token'

export const http = axios.create({
  // http 是业务 AxiosInstance；登录、profile、blogs 和 logout 都复用它。
  baseURL: '/api/v1',
  timeout: 10000,
  headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
})

const refreshClient = axios.create({
  // refreshClient 不安装业务响应拦截器，避免 refresh 401 再次触发 refresh。
  baseURL: '/api/v1',
  timeout: 10000,
  headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
})

export function getAccessToken() {
  return localStorage.getItem(ACCESS_TOKEN_KEY)
}

export function getRefreshToken() {
  return localStorage.getItem(REFRESH_TOKEN_KEY)
}

export function saveTokenPair(data) {
  localStorage.setItem(ACCESS_TOKEN_KEY, data.access_token)
  localStorage.setItem(REFRESH_TOKEN_KEY, data.refresh_token)
}

export function clearTokenPair() {
  localStorage.removeItem(ACCESS_TOKEN_KEY)
  localStorage.removeItem(REFRESH_TOKEN_KEY)
}

export function unwrap(response) {
  const body = response.data
  if (body.code !== 0) {
    const error = new Error(body.message || '业务请求失败')
    error.requestID = body.request_id || ''
    throw error
  }
  return body.data
}

export function getErrorInfo(error) {
  const body = error.response?.data
  return {
    status: error.response?.status || 0,
    message: body?.message || (error.code === 'ECONNABORTED' ? '请求超时，请稍后重试' : error.message || '请求失败'),
    requestID: body?.request_id || error.requestID || '',
  }
}

http.interceptors.request.use((config) => {
  const token = getAccessToken()
  const isLoginRequest = config.url === '/auth/login'
  if (token && !isLoginRequest) config.headers.Authorization = 'Bearer ' + token
  return config
})

let refreshPromise = null

function refreshAccessToken() {
  if (!refreshPromise) {
    refreshPromise = refreshClient
      .post('/auth/refresh', { refresh_token: getRefreshToken() })
      .then((response) => {
        const data = unwrap(response)
        saveTokenPair(data)
        return data.access_token
      })
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

function redirectToLogin() {
  if (window.location.pathname !== '/login') window.location.assign('/login')
}

http.interceptors.response.use(
  (response) => response,
  async (error) => {
    const originalRequest = error.config
    const status = error.response?.status
    const isLoginRequest = originalRequest?.url === '/auth/login'

    if (status !== 401 || !originalRequest || originalRequest._retry || isLoginRequest) {
      return Promise.reject(error)
    }
    if (!getRefreshToken()) {
      clearTokenPair()
      redirectToLogin()
      return Promise.reject(error)
    }

    originalRequest._retry = true
    try {
      const accessToken = await refreshAccessToken()
      originalRequest.headers.Authorization = 'Bearer ' + accessToken
      return http(originalRequest)
    } catch (refreshError) {
      clearTokenPair()
      redirectToLogin()
      return Promise.reject(refreshError)
    }
  },
)
