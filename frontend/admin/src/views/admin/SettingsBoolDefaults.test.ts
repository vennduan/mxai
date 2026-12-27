import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick } from 'vue'
import { createPinia } from 'pinia'
import i18n from '@/i18n'
import router from '@/router'
import Settings from './Settings.vue'
import {
  ADMIN_SECURITY_BACKEND_DEFAULTS,
  REGISTRATION_BACKEND_DEFAULTS,
  resolveSettingFlag,
} from '@/utils/settingsFlagDefaults'

// item 1047 / 端到端测试缺陷 D4：
// 后台「站点设置」的保存按钮会把**用户从未碰过**的布尔开关静默写成 true。
// 根因在后端 GET 的语义：配置从未保存过时
// internal/modules/settings/transport/http/admin_handler.go 的 Get 返回 `{}`，
// 于是字段是 undefined；前端旧写法 `raw !== false` 把 undefined 判成 true，
// 「保存更改」再把这个前端臆造的 true 写回，email_verification_enabled
// （后端默认 false）随即被翻转 —— SMTP 还是占位配置时顾客注册直接卡死。
//
// 下面的用例挂载**真实的 Settings.vue**，断言的是它真正发出去的 PUT 载荷：
// 一旦取值口径被改回 `!== false`，用例 a) 必红。

type UpdatePayload = { key: string; value: Record<string, unknown> }

// vi.mock 工厂会被提升，共享状态必须走 vi.hoisted。
const harness = vi.hoisted(() => ({
  // 每个 key 的 GET 响应（模拟后端返回值；{} 表示该配置从未保存过）
  settings: {} as Record<string, unknown>,
  updates: [] as UpdatePayload[],
}))

vi.mock('@/api/admin', () => {
  const empty = () => ({ data: { data: null } })
  return {
    adminAPI: {
      getSettings: vi.fn(async ({ key }: { key: string }) => ({
        data: { data: key in harness.settings ? harness.settings[key] : null },
      })),
      updateSettings: vi.fn(async (payload: UpdatePayload) => {
        harness.updates.push(payload)
        return { data: { data: null } }
      }),
      getSMTPSettings: empty,
      getCaptchaSettings: empty,
      getTelegramAuthSettings: empty,
      getGoogleAuthSettings: empty,
      getOrderEmailTemplateSettings: empty,
      getHomeAnnouncement: empty,
      updateTelegramAuthSettings: empty,
      updateGoogleAuthSettings: empty,
      updateSMTPSettings: empty,
      updateCaptchaSettings: empty,
      testSMTPSettings: empty,
      updateOrderEmailTemplateSettings: empty,
      resetOrderEmailTemplateSettings: empty,
      updateHomeAnnouncement: empty,
      updateNotificationCenterSettings: empty,
      getProduct: empty,
      getProducts: empty,
    },
  }
})

const flush = async () => {
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 0))
  await nextTick()
}

/**
 * 挂载设置页并等首屏 GET 落定。
 * registrationGet / adminSecurityGet 传 `{}` 即模拟「配置从未保存过」的后端响应。
 */
const mountSettings = async (
  registrationGet: Record<string, unknown> | null,
  adminSecurityGet: Record<string, unknown> | null = {},
) => {
  harness.settings = {}
  harness.updates = []
  if (registrationGet) harness.settings.registration_config = registrationGet
  if (adminSecurityGet) harness.settings.admin_security_config = adminSecurityGet

  const host = document.createElement('div')
  document.body.appendChild(host)
  const app = createApp({ render: () => h(Settings) })
  app.use(i18n)
  app.use(createPinia())
  app.use(router)
  app.mount(host)
  await flush()
  await flush()
  return { app, host }
}

const switchById = (id: string): HTMLElement => {
  const el = document.getElementById(id)
  if (!el) throw new Error(`找不到开关 #${id}`)
  return el
}

const clickSwitch = async (id: string) => {
  switchById(id).dispatchEvent(new MouseEvent('click', { bubbles: true }))
  await flush()
}

const saveButton = (): HTMLButtonElement => {
  const btn = Array.from(document.body.querySelectorAll('button')).find(
    (b) => (b.textContent || '').trim() === i18n.global.t('admin.settings.actions.save'),
  )
  if (!btn) throw new Error('找不到「保存更改」按钮')
  return btn as HTMLButtonElement
}

const payloadFor = (key: string): Record<string, unknown> => {
  const found = harness.updates.filter((u) => u.key === key).pop()
  if (!found) throw new Error(`未捕获到 key=${key} 的保存请求`)
  return found.value
}

describe('admin 站点设置布尔开关取值口径（item 1047 / D4）', () => {
  beforeEach(() => {
    i18n.global.locale.value = 'zh-CN'
  })

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('a) 配置从未保存过时一个开关都不碰，直接保存不会把 email_verification_enabled 写成 true', async () => {
    // 后端 GET 返回 {} —— 这正是出厂实例的真实状态
    await mountSettings({})

    // 表单回显必须与后端默认一致（而不是 `!== false` 造出来的 true）
    expect(switchById('email-verification-enabled').getAttribute('aria-checked')).toBe('false')
    expect(switchById('registration-enabled').getAttribute('aria-checked')).toBe('true')
    expect(switchById('invite-only-enabled').getAttribute('aria-checked')).toBe('false')
    expect(switchById('email-domain-allowlist-enabled').getAttribute('aria-checked')).toBe('false')
    expect(switchById('require-admin-2fa').getAttribute('aria-checked')).toBe('true')

    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    const value = payloadFor('registration_config')
    expect(value.email_verification_enabled).toBe(false)
    expect(value.invite_only_enabled).toBe(false)
    expect(value.email_domain_allowlist_enabled).toBe(false)
    expect(value.registration_enabled).toBe(true)
    // 后台 2FA 后端默认是 true，未碰时保持 true
    expect(payloadFor('admin_security_config').require_admin_2fa).toBe(true)
  })

  it('a2) 后端返回 null / undefined 脏字段时同样回落 false，不当成已打开', async () => {
    await mountSettings({
      registration_enabled: undefined,
      email_verification_enabled: undefined,
      invite_only_enabled: null,
      email_domain_allowlist_enabled: null,
    })

    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    const value = payloadFor('registration_config')
    expect(value.email_verification_enabled).toBe(false)
    expect(value.invite_only_enabled).toBe(false)
    expect(value.email_domain_allowlist_enabled).toBe(false)
    expect(value.registration_enabled).toBe(true)
  })

  it('b) 显式打开邮箱验证后保存，写入 true', async () => {
    await mountSettings({})

    await clickSwitch('email-verification-enabled')
    expect(switchById('email-verification-enabled').getAttribute('aria-checked')).toBe('true')

    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    expect(payloadFor('registration_config').email_verification_enabled).toBe(true)
  })

  it('c) 先打开再显式关掉后保存，写入 false（关掉不会被当成缺失）', async () => {
    await mountSettings({})

    await clickSwitch('email-verification-enabled')
    expect(switchById('email-verification-enabled').getAttribute('aria-checked')).toBe('true')
    await clickSwitch('email-verification-enabled')
    expect(switchById('email-verification-enabled').getAttribute('aria-checked')).toBe('false')

    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    expect(payloadFor('registration_config').email_verification_enabled).toBe(false)
  })

  it('c2) 后端已存 true 时回显 true，不碰就保存仍是 true（修复没有把已开启的开关洗掉）', async () => {
    await mountSettings({
      registration_enabled: true,
      invite_only_enabled: false,
      email_verification_enabled: true,
      email_domain_allowlist_enabled: false,
    })

    expect(switchById('email-verification-enabled').getAttribute('aria-checked')).toBe('true')

    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    expect(payloadFor('registration_config').email_verification_enabled).toBe(true)
  })

  it('c3) 后端已存 true 时进页面显式关掉，保存写回 false', async () => {
    await mountSettings({
      registration_enabled: true,
      email_verification_enabled: true,
    })

    await clickSwitch('email-verification-enabled')
    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    expect(payloadFor('registration_config').email_verification_enabled).toBe(false)
  })

  it('后台 2FA 显式关掉时保存写回 false（默认 true 不等于不可关）', async () => {
    await mountSettings({})

    await clickSwitch('require-admin-2fa')
    saveButton().dispatchEvent(new MouseEvent('click', { bubbles: true }))
    await flush()

    expect(payloadFor('admin_security_config').require_admin_2fa).toBe(false)
  })
})

describe('resolveSettingFlag 与后端默认口径对齐', () => {
  it('缺失值回落后端默认，绝不凭空当 true', () => {
    expect(resolveSettingFlag(undefined, false)).toBe(false)
    expect(resolveSettingFlag(null, false)).toBe(false)
    expect(resolveSettingFlag(undefined, true)).toBe(true)
    expect(resolveSettingFlag(null, true)).toBe(true)
  })

  it('显式布尔值原样采纳', () => {
    expect(resolveSettingFlag(true, false)).toBe(true)
    expect(resolveSettingFlag(false, true)).toBe(false)
  })

  it('字符串 / 数字脏值按后端 ParseBool 口径解析', () => {
    expect(resolveSettingFlag('true', false)).toBe(true)
    expect(resolveSettingFlag('on', false)).toBe(true)
    expect(resolveSettingFlag('1', false)).toBe(true)
    expect(resolveSettingFlag('false', true)).toBe(false)
    expect(resolveSettingFlag('off', true)).toBe(false)
    expect(resolveSettingFlag(0, true)).toBe(false)
    expect(resolveSettingFlag(1, false)).toBe(true)
    // 解析不出（如空串、对象）回落后端默认，而不是 true
    expect(resolveSettingFlag('', false)).toBe(false)
    expect(resolveSettingFlag('', true)).toBe(true)
    expect(resolveSettingFlag({}, true)).toBe(true)
    expect(resolveSettingFlag([], false)).toBe(false)
  })

  it('登记的默认值与后端出厂默认逐字段一致', () => {
    // normalizeRegistrationSetting：registration true，其余 false
    expect(REGISTRATION_BACKEND_DEFAULTS).toEqual({
      registration_enabled: true,
      invite_only_enabled: false,
      email_verification_enabled: false,
      email_domain_allowlist_enabled: false,
    })
    // settingssecurity.DefaultAdminSecuritySetting：强制 2FA
    expect(ADMIN_SECURITY_BACKEND_DEFAULTS).toEqual({ require_admin_2fa: true })
  })
})
