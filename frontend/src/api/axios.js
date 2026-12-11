import axios from 'axios'

function resolveApiBaseUrl() {
  if (import.meta.env.VITE_API_URL) {
    return import.meta.env.VITE_API_URL.replace(/\/+$/, '')
  }

  if (import.meta.env.DEV) {
    return 'http://localhost:8080/api'
  }

  if (typeof window === 'undefined' || !window.location) {
    return '/api'
  }

  // Вычисляем базовый путь API относительно текущего адреса (корень / или подкаталог, например /mailadmin/)
  const pathname = (window.location.pathname || '/').replace(/\/index\.html$/, '')
  const normalizedBase = pathname.replace(/\/+$/, '')
  return `${normalizedBase}/api`
}

const instance = axios.create({
  baseURL: resolveApiBaseUrl(),
  withCredentials: true // Для отправки куки с Refresh Token
})

// Интерцептор для добавления Access Token в заголовки
instance.interceptors.request.use(config => {
  const token = localStorage.getItem('accessToken')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// Общий промис обновления токена, чтобы параллельные 401 не вызывали повторную ротацию
let refreshPromise = null

function refreshAccessToken() {
  if (!refreshPromise) {
    refreshPromise = axios
      .post(`${instance.defaults.baseURL}/auth/refresh`, {}, { withCredentials: true })
      .then(({ data }) => {
        localStorage.setItem('accessToken', data.access_token)
        return data.access_token
      })
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

// Интерцептор для обработки 401 и обновления токена
instance.interceptors.response.use(
  response => response,
  async error => {
    const originalRequest = error.config
    const requestUrl = originalRequest?.url || ''
    const isLoginRequest = requestUrl.includes('/auth/login')
    const isRefreshRequest = requestUrl.includes('/auth/refresh')

    if (error.response?.status === 401 && originalRequest && !originalRequest._retry && !isLoginRequest && !isRefreshRequest) {
      originalRequest._retry = true

      try {
        const newAccessToken = await refreshAccessToken()
        originalRequest.headers = originalRequest.headers || {}
        originalRequest.headers.Authorization = `Bearer ${newAccessToken}`

        return instance(originalRequest)
      } catch (refreshError) {
        // Если обновление не удалось - разлогиниваем
        localStorage.removeItem('accessToken')
        localStorage.removeItem('user')
        window.location.hash = '/login'
        return Promise.reject(refreshError)
      }
    }

    return Promise.reject(error)
  }
)

export default instance
