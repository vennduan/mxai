import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './style.css'
import App from './App.vue'
import router from './router'
import i18n from './i18n'
import { createChunkReloadGuard } from './utils/chunkReloadGuard'
import { notifyInfo } from './utils/notify'
import { useNoticeStore } from './stores/notice'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(router)
app.use(i18n)

// 切机后旧会话在懒加载路由上会因旧 hash 的 chunk 被 SPA 兜底成 HTML 而静默白屏。
// 监听 chunk 加载失败，首次自动 reload 一次、再次失败只提示手动重载，防止无限刷新。
const t = (key: string) => i18n.global.t(key) as string
const chunkReloadGuard = createChunkReloadGuard({
  storage: window.sessionStorage,
  reload: () => window.location.reload(),
  onAutoReload: () => {
    notifyInfo(t('admin.chunkReload.autoPrompt'))
  },
  onExhausted: () => {
    // 自动刷新用尽后仍失败：常驻提示（不自动消失），引导用户手动重载，避免无限刷新
    try {
      useNoticeStore().show(t('admin.chunkReload.manualPrompt'), 'error', 0)
    } catch {
      // pinia 尚未就绪时忽略，reload 兜底仍生效
    }
  },
})

// Vite 在动态 import 的 preload 失败时派发该事件；payload 是原始错误
window.addEventListener('vite:preloadError', (event) => {
  const payload = (event as Event & { payload?: unknown }).payload
  if (chunkReloadGuard.handleError(payload ?? new Error('vite:preloadError'))) {
    event.preventDefault()
  }
})

// 兜底：部分失败不经由 preload helper（例如直接抛出的 import 错误），由路由错误钩子接住
router.onError((error) => {
  chunkReloadGuard.handleError(error)
})

// 页面正常跑满一段时间且没有出现 chunk 错误，说明当前版本已就绪：清零计数，
// 让同一长期存活的标签页在未来的新部署里也能再次自恢复。
// 若这段时间里出现过 chunk 错误（reload 没救活），不清零，配合计数上限彻底防循环。
window.setTimeout(() => {
  chunkReloadGuard.resetIfHealthy()
}, 12000)

app.mount('#app')
