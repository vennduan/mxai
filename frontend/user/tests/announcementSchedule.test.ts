import test from 'node:test'
import assert from 'node:assert/strict'
import { useAnnouncement } from '../src/composables/useAnnouncement.ts'

const TEST_DELAY_MS = 20

// 最小 localStorage / sessionStorage 替身（useAnnouncement 只在调用时读取）
const store = () => {
  const map = new Map<string, string>()
  return {
    getItem: (k: string) => (map.has(k) ? map.get(k)! : null),
    setItem: (k: string, v: string) => void map.set(k, String(v)),
    removeItem: (k: string) => void map.delete(k),
    clear: () => map.clear(),
  }
}

const globalAny = globalThis as any
globalAny.localStorage = store()
globalAny.sessionStorage = store()

test('scheduleShow 到点才打开弹窗', async () => {
  const { scheduleShow } = useAnnouncement()
  let opened = 0
  const cancel = scheduleShow(() => { opened += 1 }, TEST_DELAY_MS)
  assert.equal(opened, 0)
  await new Promise((r) => setTimeout(r, TEST_DELAY_MS + 120))
  assert.equal(opened, 1)
  cancel()
})

test('取消后即使到点也不打开', async () => {
  const { scheduleShow } = useAnnouncement()
  let opened = 0
  const cancel = scheduleShow(() => { opened += 1 }, TEST_DELAY_MS)
  cancel()
  await new Promise((r) => setTimeout(r, TEST_DELAY_MS + 120))
  assert.equal(opened, 0)
})

test('session 内关闭过的公告仍按版本判断', () => {
  const { shouldShow, closeForSession } = useAnnouncement()
  const announcement = { type: 'info', title: {}, content: {}, version: 'v1' }
  assert.equal(shouldShow(announcement), true)
  closeForSession('v1')
  assert.equal(shouldShow(announcement), false)
  assert.equal(shouldShow({ ...announcement, version: 'v2' }), true)
})