import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, ref } from 'vue'
import { createPinia } from 'pinia'
import i18n from '@/i18n'
import PaymentChannelModal from './PaymentChannelModal.vue'
import { epayDefaultNotifyURL, epayDefaultReturnURL } from '@/utils/paymentChannelDefaults'

// 挂载渠道表单弹窗（新建模式）。
// 用 render 函数而不是 template 字符串：vitest 走的是 vue runtime-only 构建，
// 没有模板编译器。
const mountCreateModal = async () => {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const open = ref(false)
  const app = createApp({
    render: () =>
      h(PaymentChannelModal, {
        modelValue: open.value,
        channelId: null,
        'onUpdate:modelValue': (value: boolean) => {
          open.value = value
        },
      }),
  })
  app.use(i18n)
  app.use(createPinia())
  app.mount(host)
  open.value = true
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
  return { app, host }
}

const queryInput = (placeholder: string) =>
  document.body.querySelector<HTMLInputElement>(`input[placeholder="${placeholder}"]`)

const flush = async () => {
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

describe('新建 epay 渠道表单', () => {
  let originalFetch: typeof globalThis.fetch

  beforeEach(() => {
    originalFetch = globalThis.fetch
  })

  afterEach(() => {
    globalThis.fetch = originalFetch
    document.body.innerHTML = ''
  })

  it('打开即预填回调 / 返回路径', async () => {
    await mountCreateModal()
    const notifyInput = queryInput('https://example.com/api/v1/payments/callback')
    const returnInput = queryInput('https://example.com/pay')
    expect(notifyInput).not.toBeNull()
    expect(notifyInput?.value).toBe(epayDefaultNotifyURL)
    expect(returnInput?.value).toBe(epayDefaultReturnURL)
  })

  it('后端回显缺失字段时把对应输入框标红并给出字段提示', async () => {
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/payment-channels')) {
        // 后端字段级错误：消息带字段名，data.field 给出字段名
        return {
          ok: true,
          status: 200,
          json: async () => ({
            status_code: 400,
            msg: '支付渠道配置缺少必填字段：notify_url',
            data: { field: 'notify_url' },
          }),
        }
      }
      return {
        ok: true,
        status: 200,
        json: async () =>
          url.includes('member-level')
            ? { status_code: 0, msg: 'success', data: [] }
            : { status_code: 0, msg: 'success', data: { items: [], total: 0 } },
      }
    }) as unknown as typeof globalThis.fetch

    await mountCreateModal()
    const form = document.body.querySelector('form')
    expect(form).not.toBeNull()
    form?.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flush()

    const notifyInput = queryInput('https://example.com/api/v1/payments/callback')
    expect(notifyInput?.className).toContain('border-destructive')
    const hint = document.body.querySelector('p.text-destructive')
    expect(hint?.textContent || '').toContain('通知地址')
  })
})
