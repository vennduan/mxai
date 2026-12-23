import { describe, expect, it } from 'vitest'
import {
  createChunkReloadGuard,
  isChunkLoadError,
  DEFAULT_CHUNK_RELOAD_GUARD_KEY,
} from './chunkReloadGuard'

const makeStorage = () => {
  const map = new Map<string, string>()
  return {
    getItem: (k: string) => (map.has(k) ? map.get(k)! : null),
    setItem: (k: string, v: string) => void map.set(k, String(v)),
    removeItem: (k: string) => void map.delete(k),
  }
}

const FETCH_ERROR = new TypeError(
  'Failed to fetch dynamically imported module: https://x/assets/Products-old.js',
)

describe('admin chunkReloadGuard', () => {
  it('isChunkLoadError 命中各引擎的动态 import 失败文案', () => {
    expect(isChunkLoadError(FETCH_ERROR)).toBe(true)
    expect(isChunkLoadError('error loading dynamically imported module')).toBe(true)
    expect(isChunkLoadError('Importing a module script failed.')).toBe(true)
    expect(isChunkLoadError("Unexpected token '<'")).toBe(true)
    expect(
      isChunkLoadError(
        new Error('Failed to load resource: text/html is not a valid JavaScript MIME type'),
      ),
    ).toBe(true)
  })

  it('isChunkLoadError 不误伤普通错误', () => {
    expect(isChunkLoadError(new Error('Cannot read properties of undefined'))).toBe(false)
    expect(isChunkLoadError('Network request failed')).toBe(false)
    expect(isChunkLoadError(null)).toBe(false)
    expect(isChunkLoadError(undefined)).toBe(false)
  })

  it('首次 chunk 失败自动 reload 一次', () => {
    const storage = makeStorage()
    let reloads = 0
    let autoPrompts = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      onAutoReload: () => {
        autoPrompts += 1
      },
      autoReloadDelayMs: 0,
    })

    const handled = guard.handleError(FETCH_ERROR)
    expect(handled).toBe(true)
    expect(autoPrompts).toBe(1)
    expect(reloads).toBe(1)
    expect(storage.getItem(DEFAULT_CHUNK_RELOAD_GUARD_KEY)).toBe('1')
  })

  it('reload 后再次失败只提示、不再自动刷新（防无限循环）', () => {
    const storage = makeStorage()
    let reloads = 0
    let exhausted = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      onExhausted: () => {
        exhausted += 1
      },
      autoReloadDelayMs: 0,
    })

    guard.handleError(FETCH_ERROR) // 第一次：自动 reload
    // 模拟 reload 后页面重载，重新创建 guard（计数仍留在 sessionStorage）
    const guardAfterReload = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      onExhausted: () => {
        exhausted += 1
      },
      autoReloadDelayMs: 0,
    })
    const handled = guardAfterReload.handleError(FETCH_ERROR)

    expect(handled).toBe(true)
    expect(reloads).toBe(1) // 只允许自动刷新一次
    expect(exhausted).toBe(1) // 第二次失败应走手动提示分支
  })

  it('同一帧内 preloadError 与 router.onError 重复触发只刷新一次', () => {
    const storage = makeStorage()
    let reloads = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      autoReloadDelayMs: 0,
    })

    expect(guard.handleError(FETCH_ERROR)).toBe(true)
    expect(guard.handleError(FETCH_ERROR)).toBe(true)
    expect(reloads).toBe(1)
  })

  it('成功后 reset 清零，允许未来新部署再次自恢复', () => {
    const storage = makeStorage()
    let reloads = 0
    let exhausted = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      onExhausted: () => {
        exhausted += 1
      },
      autoReloadDelayMs: 0,
    })

    guard.handleError(FETCH_ERROR) // 自动刷新一次，计数=1
    guard.reset() // 新版本已生效/成功导航
    expect(storage.getItem(DEFAULT_CHUNK_RELOAD_GUARD_KEY)).toBeNull()

    guard.handleError(FETCH_ERROR) // 计数已清零，可再次自动刷新
    expect(reloads).toBe(2)
    expect(exhausted).toBe(0)
  })

  it('本次加载无 chunk 错误时 resetIfHealthy 清零，可重新武装', () => {
    const storage = makeStorage()
    let reloads = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      autoReloadDelayMs: 0,
    })

    guard.handleError(FETCH_ERROR) // 计数=1
    expect(storage.getItem(DEFAULT_CHUNK_RELOAD_GUARD_KEY)).toBe('1')
    // 模拟新一次页面加载：新建 guard（sawChunkError 为 false），健康计时到点后清零
    const healthyLoad = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      autoReloadDelayMs: 0,
    })
    expect(healthyLoad.resetIfHealthy()).toBe(true)
    expect(storage.getItem(DEFAULT_CHUNK_RELOAD_GUARD_KEY)).toBeNull()
  })

  it('本次加载出现过 chunk 错误时 resetIfHealthy 不清零，防循环', () => {
    const storage = makeStorage()
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {},
      autoReloadDelayMs: 0,
    })

    guard.handleError(FETCH_ERROR) // sawChunkError=true, 计数=1
    expect(guard.resetIfHealthy()).toBe(false) // 出现过错误不允许重新武装
    expect(storage.getItem(DEFAULT_CHUNK_RELOAD_GUARD_KEY)).toBe('1')
  })

  it('非 chunk 错误不触发刷新', () => {
    const storage = makeStorage()
    let reloads = 0
    const guard = createChunkReloadGuard({
      storage,
      reload: () => {
        reloads += 1
      },
      autoReloadDelayMs: 0,
    })

    expect(guard.handleError(new Error('Cannot read properties of undefined'))).toBe(false)
    expect(reloads).toBe(0)
  })
})
