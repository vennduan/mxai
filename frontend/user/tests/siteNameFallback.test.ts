import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

import { resolveSiteName } from '../src/utils/siteName.ts'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const localesDir = join(root, 'src', 'i18n', 'locales')
const read = (rel: string) => readFileSync(join(root, rel), 'utf-8')

// item 858：前台站点名兜底曾硬编码上游出厂名 'Dujiao-Next'，
// 站点没配 brand.site_name 时会把上游项目名当成自己的品牌对外展示。
// 这里钉死：兜底走 i18n common.siteName，且三语一致、不再含上游名。

test('三语 common.siteName 兜底一致且不含上游出厂名', () => {
  const values = ['zh-CN', 'zh-TW', 'en-US'].map((locale) => {
    const messages = JSON.parse(read(`src/i18n/locales/${locale}.json`))
    return messages.common.siteName as string
  })

  for (const value of values) {
    assert.equal(typeof value, 'string')
    assert.notEqual(value.trim(), '', 'siteName 兜底不能为空')
    assert.equal(value.includes('Dujiao-Next'), false, `siteName 兜底仍含上游出厂名: ${value}`)
  }
  assert.equal(new Set(values).size, 1, `三语 siteName 兜底不一致: ${values.join(' / ')}`)
})

test('resolveSiteName：已配置用配置值，未配置用中性兜底', () => {
  assert.equal(resolveSiteName('  我的商店  ', 'MxAI'), '我的商店')
  assert.equal(resolveSiteName('', 'MxAI'), 'MxAI')
  assert.equal(resolveSiteName('   ', 'MxAI'), 'MxAI')
  assert.equal(resolveSiteName(undefined, 'MxAI'), 'MxAI')
  assert.equal(resolveSiteName(null, 'MxAI'), 'MxAI')
  assert.equal(resolveSiteName(123, 'MxAI'), 'MxAI')
})

test('品牌位与登录/注册/找回/404/条款页不再硬编码上游出厂名', () => {
  const files = [
    'src/components/Navbar.vue',
    'src/components/reseller-console/ResellerConsoleTopbar.vue',
    'src/composables/useLogin.ts',
    'src/composables/useRegister.ts',
    'src/composables/useForgot.ts',
    'src/composables/useNotFound.ts',
    'src/composables/useLegal.ts',
  ]
  for (const file of files) {
    assert.equal(read(file).includes('Dujiao-Next'), false, `${file} 仍硬编码上游出厂名`)
    assert.equal(read(file).includes('resolveSiteName'), true, `${file} 未走中性兜底`)
  }
})

test('页脚页脚品牌位走中性兜底；上游出处链接原样保留', () => {
  const footer = read('src/components/Footer.vue')
  assert.equal(footer.includes("resolveSiteName(config.value?.brand?.site_name, t('common.siteName'))"), true)
  // 页脚里剩下的 Dujiao-Next 只允许出现在指向 github.com/dujiao-next 的上游出处链接上。
  const occurrences = footer.split('Dujiao-Next').length - 1
  assert.equal(occurrences, 2, `页脚里出现了预期外的上游出厂名（${occurrences} 处）`)
  assert.equal(footer.includes('href="https://github.com/dujiao-next"'), true)
})

test('未配置 contact 时前台不渲染 Telegram / WhatsApp 入口', () => {
  const footer = read('src/components/Footer.vue')
  assert.equal(footer.includes('v-if="config?.contact?.telegram"'), true)
  assert.equal(footer.includes('v-if="config?.contact?.whatsapp"'), true)
})
