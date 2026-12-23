// 切机（部署新版本）后旧会话的自恢复（admin 端，与 user 端 #96 同构）。
//
// 旧会话的入口 JS 里固化着上一版部署的 chunk hash。部署新版本后，旧 hash 的 chunk 文件已被替换，
// 请求会命中后端的 SPA 兜底返回 index.html（200 + text/html），浏览器 import() 拿不到 JS，
// 抛 "Failed to fetch dynamically imported module"，懒加载路由于是静默白屏。
//
// 这里监听 Vite 的 vite:preloadError（以及 vue-router 的 onError 作为兜底），失败时：
//   1. 首次失败：给提示并自动 reload 一次（reload 后 index.html 是最新的，chunk hash 随之一致，即可恢复）；
//   2. reload 后仍失败：不再自动刷新，只提示用户手动重载，避免陷入无限刷新。
// 是否已自动刷新过记录在 sessionStorage（同一标签页会话内跨 reload 保留），因此有硬性上限。
//
// 与 user 端的实现逻辑一致，仅 sessionStorage 键不同，避免 admin 与 user 两个 SPA
// 在同一源/标签页下共用同一计数互相干扰。

export interface ChunkReloadStorage {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

export interface ChunkReloadGuardOptions {
  storage: ChunkReloadStorage
  reload: () => void
  /** 触发自动 reload 前调用，用于给出提示 */
  onAutoReload?: (error: unknown) => void
  /** 自动 reload 次数用尽、再次失败时调用，用于提示用户手动重载 */
  onExhausted?: (error: unknown) => void
  /** 同一会话内最多自动 reload 几次，默认 1 */
  maxAutoReloads?: number
  /** 自动 reload 前的延迟（毫秒），让提示有机会渲染，默认 800 */
  autoReloadDelayMs?: number
  /** sessionStorage 中记录次数的键 */
  guardKey?: string
}

export interface ChunkReloadGuard {
  /** 处理一个错误；命中 chunk 加载失败并已处理返回 true，否则返回 false */
  handleError: (error: unknown) => boolean
  /** 直接清零计数（无条件），允许未来再次自恢复 */
  reset: () => void
  /**
   * 仅在本次页面加载期间没有发生过 chunk 错误时清零计数，返回是否清零。
   * 用于「页面已正常运行一段时间」时重新武装自恢复能力，可跨多次部署生效；
   * 若本次加载出现过 chunk 错误（说明 reload 没能救活）则不动，配合计数上限彻底防循环。
   */
  resetIfHealthy: () => boolean
}

export const DEFAULT_CHUNK_RELOAD_GUARD_KEY = 'mxai:admin-chunk-reload-count'
export const DEFAULT_MAX_AUTO_RELOADS = 1
export const DEFAULT_AUTO_RELOAD_DELAY_MS = 800

// 各浏览器/引擎在动态 import 失败时的报错文案，大小写不敏感匹配
const CHUNK_ERROR_PATTERNS = [
  'failed to fetch dynamically imported module',
  'error loading dynamically imported module',
  'importing a module script failed',
  'is not a valid javascript mime type',
  'expected a javascript-or-wasm module script',
  "unexpected token '<'",
  'loading chunk',
  'loading css chunk',
  'unable to preload css',
]

const extractMessage = (error: unknown): string => {
  if (typeof error === 'string') {
    return error
  }
  if (error && typeof error === 'object') {
    const message = (error as { message?: unknown }).message
    if (typeof message === 'string') {
      return message
    }
  }
  return ''
}

export const isChunkLoadError = (error: unknown): boolean => {
  const message = extractMessage(error).toLowerCase()
  if (!message) {
    return false
  }
  return CHUNK_ERROR_PATTERNS.some((pattern) => message.includes(pattern))
}

export const createChunkReloadGuard = (options: ChunkReloadGuardOptions): ChunkReloadGuard => {
  const {
    storage,
    reload,
    onAutoReload,
    onExhausted,
    maxAutoReloads = DEFAULT_MAX_AUTO_RELOADS,
    autoReloadDelayMs = DEFAULT_AUTO_RELOAD_DELAY_MS,
    guardKey = DEFAULT_CHUNK_RELOAD_GUARD_KEY,
  } = options

  const readCount = (): number => {
    try {
      const raw = storage.getItem(guardKey)
      const parsed = raw === null ? 0 : Number.parseInt(raw, 10)
      return Number.isFinite(parsed) && parsed > 0 ? parsed : 0
    } catch {
      return 0
    }
  }

  const writeCount = (value: number) => {
    try {
      storage.setItem(guardKey, String(value))
    } catch {
      // sessionStorage 不可用（隐私模式等）时退化为「本次失败直接触发一次 reload」，
      // 无法跨 reload 记数，但仍在单次加载内靠 reloadScheduled 去重，不会同帧重复刷新
    }
  }

  // 同一次失败可能同时从 vite:preloadError 和 router.onError 两条路径进来，用标志位去重
  let reloadScheduled = false
  // 本次页面加载是否出现过 chunk 错误（用于 resetIfHealthy 判断是否可以重新武装）
  let sawChunkError = false

  const handleError = (error: unknown): boolean => {
    if (!isChunkLoadError(error)) {
      return false
    }
    sawChunkError = true
    if (reloadScheduled) {
      return true
    }

    const count = readCount()
    if (count < maxAutoReloads) {
      writeCount(count + 1)
      reloadScheduled = true
      onAutoReload?.(error)
      if (autoReloadDelayMs > 0) {
        setTimeout(reload, autoReloadDelayMs)
      } else {
        reload()
      }
      return true
    }

    onExhausted?.(error)
    return true
  }

  const reset = () => {
    reloadScheduled = false
    sawChunkError = false
    try {
      storage.removeItem(guardKey)
    } catch {
      // ignore
    }
  }

  const resetIfHealthy = () => {
    if (sawChunkError) {
      return false
    }
    reset()
    return true
  }

  return { handleError, reset, resetIfHealthy }
}
