import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createPinia } from 'pinia'
import i18n from '@/i18n'
import router from '@/router'
import Reconciliation from './Reconciliation.vue'

// 对账页顶部/弹窗里的“此页用于上游采购对账”提示。
// 单站自营商户没有上游采购，ConnectionID 选不出来，整页不可用；
// 提示必须把用户导向真实存在的支付记录导出入口。
vi.mock('@/api/admin', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/admin')>()
  return {
    ...actual,
    adminAPI: {
      ...actual.adminAPI,
      // 单站自营商户视角：没有任何上游站点连接
      getSiteConnections: vi.fn(async () => ({ data: { data: [] } })),
      getReconciliationJobs: vi.fn(async () => ({
        data: {
          data: [],
          pagination: { page: 1, page_size: 20, total: 0, total_page: 1 },
        },
      })),
      getComplianceStatus: vi.fn(async () => ({ data: { data: { acknowledged: true } } })),
    },
  }
})

const flush = async () => {
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

const mountPage = async () => {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp({
    render: () => h(Reconciliation),
  })
  app.use(i18n)
  app.use(createPinia())
  app.use(router)
  app.mount(host)
  await flush()
  return { app, host }
}

const findButtonByText = (text: string): HTMLButtonElement | undefined =>
  Array.from(document.body.querySelectorAll('button')).find((btn) =>
    (btn.textContent || '').includes(text),
  )

describe('admin 对账中心范围提示', () => {
  beforeEach(() => {
    i18n.global.locale.value = 'zh-CN'
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.clearAllMocks()
  })

  it('页面顶部提示此页用于上游采购对账，并给出支付记录导出入口', async () => {
    const { app, host } = await mountPage()

    const scopeNotice = i18n.global.t('reconciliation.scopeNotice')
    expect(scopeNotice).toContain('上游')
    expect(host.textContent || '').toContain(scopeNotice)

    // 入口链接必须指向真实存在的路由
    const link = host.querySelector<HTMLAnchorElement>('a[href="/payments"]')
    expect(link).not.toBeNull()
    expect((link?.textContent || '').trim()).toBe(i18n.global.t('reconciliation.scopeNoticeLink'))

    // 支付记录页在真实路由表里确实存在
    const paymentsRoute = router.getRoutes().find((r) => r.name === 'payments')
    expect(paymentsRoute?.path).toBe('/payments')

    app.unmount()
  })

  it('提示在“发起对账”弹窗的连接选择控件之前，用户选不到连接时能立刻看到', async () => {
    const { app } = await mountPage()

    const newJobButton = findButtonByText(i18n.global.t('reconciliation.newJob'))
    expect(newJobButton).toBeDefined()
    newJobButton?.click()
    await flush()

    const hint = i18n.global.t('reconciliation.form.connectionScopeHint')
    expect(document.body.textContent || '').toContain(hint)

    // 弹窗内也有指向支付记录导出的链接
    const dialogLinks = Array.from(document.body.querySelectorAll('a[href="/payments"]'))
    expect(dialogLinks.length).toBeGreaterThan(0)

    // 交换验证：页面顶部提示在弹窗打开时位于模态层之下（不在 role=dialog 内），
    // 所以“选不到连接”的具体卡点必须靠弹窗内这句才能立刻看到。
    const dialog = document.body.querySelector('[role="dialog"]')
    expect(dialog).not.toBeNull()
    expect(dialog?.textContent || '').toContain(hint)
    expect(dialog?.textContent || '').not.toContain(i18n.global.t('reconciliation.scopeNotice'))

    app.unmount()
  })

  it('三种语言都补齐了提示文案', () => {
    for (const locale of ['zh-CN', 'zh-TW', 'en-US'] as const) {
      i18n.global.locale.value = locale
      expect(i18n.global.t('reconciliation.scopeNotice')).toBeTruthy()
      expect(i18n.global.t('reconciliation.scopeNoticeLink')).toBeTruthy()
      expect(i18n.global.t('reconciliation.form.connectionScopeHint')).toBeTruthy()
    }
  })
})
