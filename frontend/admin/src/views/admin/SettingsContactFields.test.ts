import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import i18n from '@/i18n'

// §S-BRANDCONTACT J4：后台「联系方式」表单补齐 email / support_url 两个输入框与三语 label。
const here = dirname(fileURLToPath(import.meta.url))
const view = readFileSync(join(here, 'Settings.vue'), 'utf-8')

describe('§S-BRANDCONTACT J4 后台站点设置 contact 表单', () => {
  it('Settings.vue 绑定并渲染 email / support_url 输入框', () => {
    expect(view).toContain('form.contact.email')
    expect(view).toContain('form.contact.support_url')
    expect(view).toContain("t('admin.settings.contact.email')")
    expect(view).toContain("t('admin.settings.contact.emailPlaceholder')")
    expect(view).toContain("t('admin.settings.contact.supportUrl')")
    expect(view).toContain("t('admin.settings.contact.supportUrlPlaceholder')")
  })

  it('三语 admin.settings.contact label 齐全', () => {
    for (const locale of ['zh-CN', 'zh-TW', 'en-US'] as const) {
      const contact = (i18n.global.getLocaleMessage(locale) as any).admin.settings.contact
      for (const key of ['email', 'emailPlaceholder', 'supportUrl', 'supportUrlPlaceholder']) {
        expect(typeof contact[key], `${locale} admin.settings.contact.${key}`).toBe('string')
        expect(contact[key].trim(), `${locale} admin.settings.contact.${key}`).not.toBe('')
      }
    }
  })
})
