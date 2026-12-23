import i18n from '@/i18n'
import type { ApiResponse } from './types'
import { notifyError } from '@/utils/notify'
import { adminUrl } from '@/utils/adminBase'

export type { ApiResponse }

const t = (key: string, params?: Record<string, unknown>) =>
  (params ? i18n.global.t(key, params) : i18n.global.t(key)) as string

interface NotifiedError extends Error {
  __notified?: boolean
  // payload 带上后端返回的完整响应体，便于调用方读取结构化信息
  // （如渠道配置错误回显的缺失字段名 data.field）。
  payload?: unknown
}

const createNotifiedError = (message: string, payload?: unknown): NotifiedError => {
  const error = new Error(message) as NotifiedError
  error.__notified = true
  if (payload !== undefined) {
    error.payload = payload
  }
  return error
}

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || ''
const API_PREFIX = '/api/v1'

const redirectToLogin = () => {
  localStorage.removeItem('admin_token')
  window.location.href = adminUrl('/login')
}

const isLoginEndpoint = (url: string) => /\/admin\/login\b/.test(url)

interface RequestOptions {
  params?: Record<string, any>
  headers?: Record<string, string>
  blob?: boolean
  data?: any
  [key: string]: any
}

function buildUrl(base: string, path: string, params?: Record<string, any>): string {
  const url = `${base}${path}`
  if (!params) return url
  const searchParams = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null) {
      searchParams.append(key, String(value))
    }
  }
  const qs = searchParams.toString()
  return qs ? `${url}?${qs}` : url
}

function getLocale(): string {
  return (i18n.global.locale as any).value || i18n.global.locale || ''
}

function getHttpErrorMessage(status: number): string {
  switch (status) {
    case 401: return t('common.api.unauthorized')
    case 403: return t('common.api.forbidden')
    case 404: return t('common.api.notFound')
    case 500: return t('common.api.serverError')
    case 502: return t('common.api.badGateway')
    case 503: return t('common.api.serviceUnavailable')
    default: return t('common.api.requestFailedStatus', { status })
  }
}

const baseURL = `${API_BASE_URL}${API_PREFIX}`
// 与后端 http.Server WriteTimeout（60s）对齐，大表查询/导出/上传不应被前端提前中断
const timeout = 60000

function responseHeadersToObject(headers: Headers): Record<string, string> {
  const result: Record<string, string> = {}
  headers.forEach((value, key) => {
    result[key] = value
  })
  return result
}

async function readBlobErrorMessage(blob: Blob, fallbackMessage: string): Promise<string> {
  try {
    const text = await blob.text()
    const payload = JSON.parse(text)
    return payload?.msg || fallbackMessage
  } catch {
    return fallbackMessage
  }
}

async function request(method: string, path: string, bodyOrOptions?: any, options?: RequestOptions): Promise<{ data: any; headers?: Record<string, string> }> {
  let body: any = undefined
  let opts: RequestOptions = {}

  if (method === 'GET' || method === 'DELETE') {
    opts = bodyOrOptions || {}
    if (opts.data) {
      body = opts.data
    }
  } else {
    body = bodyOrOptions
    opts = options || {}
  }

  const url = buildUrl(baseURL, path, opts.params)
  const headers: Record<string, string> = { ...opts.headers }

  const locale = getLocale()
  if (locale) {
    headers['X-Lang'] = locale
  }

  const token = localStorage.getItem('admin_token')
  if (token) {
    headers['Authorization'] = `Bearer ${token}`
  }

  if (body !== undefined && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
  }

  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeout)

  let response: Response
  try {
    response = await fetch(url, {
      method,
      headers,
      body: body instanceof FormData ? body : body !== undefined ? JSON.stringify(body) : undefined,
      signal: controller.signal,
    })
  } catch (err: any) {
    const message = t(err?.name === 'AbortError' ? 'common.api.timeout' : 'common.api.networkError')
    notifyError(message)
    return Promise.reject(createNotifiedError(message))
  } finally {
    clearTimeout(timer)
  }

  // Blob response
  if (opts.blob) {
    const contentType = response.headers.get('content-type') || ''
    const blob = await response.blob()
    if (!response.ok) {
      const fallbackMessage = getHttpErrorMessage(response.status)
      const message = contentType.includes('application/json')
        ? await readBlobErrorMessage(blob, fallbackMessage)
        : fallbackMessage
      if (response.status === 401 && !isLoginEndpoint(path)) {
        redirectToLogin()
      }
      notifyError(message)
      return Promise.reject(createNotifiedError(message))
    }
    if (contentType.includes('application/json')) {
      const fallbackMessage = t('common.api.requestFailed')
      const message = await readBlobErrorMessage(blob, fallbackMessage)
      notifyError(message)
      return Promise.reject(createNotifiedError(message))
    }
    return { data: blob, headers: responseHeadersToObject(response.headers) }
  }

  // Parse JSON
  let data: ApiResponse
  try {
    data = await response.json()
  } catch {
    if (!response.ok) {
      const status = response.status
      const message = getHttpErrorMessage(status)
      if (status === 401 && !isLoginEndpoint(path)) {
        redirectToLogin()
      }
      notifyError(message)
      return Promise.reject(createNotifiedError(message))
    }
    const message = t('common.api.responseMissing')
    notifyError(message)
    return Promise.reject(createNotifiedError(message))
  }

  // HTTP error with JSON body
  if (!response.ok) {
    const status = response.status
    const message = data?.msg || getHttpErrorMessage(status)
    if (status === 401 && !isLoginEndpoint(path)) {
      redirectToLogin()
    }
    notifyError(message)
    return Promise.reject(createNotifiedError(message))
  }

  // Business error check
  if (typeof data.status_code !== 'undefined' && data.status_code !== 0) {
    const fallbackMessage = t('common.api.requestFailed')
    const message = data.msg || fallbackMessage
    if (data.status_code === 401 && !isLoginEndpoint(path)) {
      notifyError(message)
      redirectToLogin()
      return Promise.reject(createNotifiedError(message))
    }
    // 合规声明拦截：消息由路由守卫/页面 wrapper 处理，不展示通用 toast
    if (message === 'compliance_required' || message === 'compliance_required_by_super_admin') {
      return Promise.reject(createNotifiedError(message))
    }
    // 超管强制 2FA：未绑定时后端只放行绑定接口。这里引导到「安全」页完成绑定，
    // 不弹通用 toast；绑定接口本身在白名单内，不会形成重定向循环。
    const errorCode = (data?.data as { code?: string } | undefined)?.code
    if (errorCode === 'admin_2fa_binding_required') {
      notifyError(message)
      const securityPath = adminUrl('/security')
      if (window.location.pathname !== securityPath) {
        window.location.href = securityPath
      }
      return Promise.reject(createNotifiedError(message))
    }
    notifyError(message)
    return Promise.reject(createNotifiedError(message, data))
  }

  return { data }
}

export interface UploadProgress {
  loaded: number
  total: number
  percent: number
}

// 上传走 XHR：fetch 没有上传进度事件，无法区分「上传中」与「服务端处理中」。
export function uploadWithProgress(
  path: string,
  body: FormData,
  onProgress?: (progress: UploadProgress) => void,
): Promise<{ data: any }> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open("POST", buildUrl(baseURL, path))
    xhr.timeout = timeout
    const locale = getLocale()
    if (locale) xhr.setRequestHeader("X-Lang", locale)
    const token = localStorage.getItem("admin_token")
    if (token) xhr.setRequestHeader("Authorization", `Bearer ${token}`)

    xhr.upload.onprogress = (event) => {
      if (!onProgress || !event.lengthComputable) return
      onProgress({
        loaded: event.loaded,
        total: event.total,
        percent: event.total > 0 ? Math.round((event.loaded / event.total) * 100) : 0,
      })
    }

    xhr.onload = () => {
      let payload: any = null
      try {
        payload = JSON.parse(xhr.responseText)
      } catch {
        const message = t('common.api.responseMissing')
        notifyError(message)
        reject(createNotifiedError(message))
        return
      }
      if (xhr.status === 401 && !isLoginEndpoint(path)) {
        redirectToLogin()
      }
      const message = payload?.msg
      if (xhr.status < 200 || xhr.status >= 300 || (typeof payload?.status_code !== "undefined" && payload.status_code !== 0)) {
        const finalMessage = message || t('common.api.requestFailed')
        notifyError(finalMessage)
        reject(createNotifiedError(finalMessage))
        return
      }
      resolve({ data: payload })
    }

    xhr.onerror = () => {
      const message = t('common.api.networkError')
      notifyError(message)
      reject(createNotifiedError(message))
    }
    xhr.ontimeout = () => {
      const message = t('common.api.timeout')
      notifyError(message)
      reject(createNotifiedError(message))
    }

    xhr.send(body)
  })
}

export const api = {
  get: (path: string, options?: RequestOptions) => request('GET', path, options),
  post: (path: string, body?: any, options?: RequestOptions) => request('POST', path, body, options),
  put: (path: string, body?: any, options?: RequestOptions) => request('PUT', path, body, options),
  patch: (path: string, body?: any, options?: RequestOptions) => request('PATCH', path, body, options),
  delete: (path: string, options?: RequestOptions) => request('DELETE', path, options),
}
