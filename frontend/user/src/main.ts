import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createHead } from '@unhead/vue/client'
import './style.css'
import App from './App.vue'
import router, { warmupCommonRoutes } from './router'
import i18n, { detectLocale, setI18nLocale, warmupLocaleMessages } from './i18n'
import { useTelegramMiniAppStore } from './stores/telegramMiniApp'
import { useCartStore } from './stores/cart'
import { initTemplateOverride } from './templates/registry'
import { toast } from './composables/useToast'
import { createChunkReloadGuard } from './utils/chunkReloadGuard'

// 全站只做暗色：在 createApp 之前挂 .dark，保证首屏就命中 dark: 变体，不闪亮色
document.documentElement.classList.add('dark')

// 预览用：?template=vault 持久化激活模板（站长正式切换走站点配置）
initTemplateOverride()

// 控制台横幅走中性站点品牌兜底（i18n common.siteName），不再打上游出厂品牌与上游仓库地址。
const brandLog = (globalThis as any).console?.log?.bind(console)
brandLog?.(
  `%c ${i18n.global.t('common.siteName')} %c Digital Commerce Platform `,
  'background:#0071e3;color:#fff;padding:4px 8px;border-radius:4px 0 0 4px;font-weight:bold;',
  'background:#1d1d1f;color:#f5f5f7;padding:4px 8px;border-radius:0 4px 4px 0;',
)

const app = createApp(App)
const head = createHead()
const pinia = createPinia()

app.use(pinia)
app.use(head)
app.use(router)
app.use(i18n)

// 切机后旧会话在懒加载路由上会因旧 hash 的 chunk 被 SPA 兜底成 HTML 而静默白屏。
// 监听 chunk 加载失败，首次自动 reload 一次、再次失败只提示手动重载，防止无限刷新。
const t = (key: string) => i18n.global.t(key) as string
const chunkReloadGuard = createChunkReloadGuard({
  storage: window.sessionStorage,
  reload: () => window.location.reload(),
  onAutoReload: () => {
    toast.info(t('chunkReload.autoPrompt'), { duration: 4000 })
  },
  onExhausted: () => {
    toast.error(t('chunkReload.manualPrompt'), {
      duration: 60000,
      action: { label: t('chunkReload.reload'), onClick: () => window.location.reload() },
    })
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

// 非默认语言的语言包为懒加载 chunk，挂载前并行加载，避免首屏文案闪现兜底语言
Promise.all([
  useTelegramMiniAppStore(pinia).init(),
  setI18nLocale(detectLocale()),
]).then(() => {
  app.mount('#app')
  // 已登录用户启动时以服务端购物车为准拉取一次（游客为空操作），保证换设备后可见。
  void useCartStore(pinia).init()
})

void router.isReady().then(() => {
    warmupCommonRoutes()
    warmupLocaleMessages()
})
