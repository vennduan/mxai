import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const localesDir = join(here, '..', 'src', 'i18n', 'locales')
const localeCodes = ['zh-CN', 'zh-TW', 'en-US'] as const

type Locale = (typeof localeCodes)[number]
type Flat = Record<string, string>

const flatten = (value: unknown, prefix = ''): Flat => {
  const out: Flat = {}
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
      Object.assign(out, flatten(child, prefix ? `${prefix}.${key}` : key))
    }
    return out
  }
  if (typeof value === 'string') out[prefix] = value
  return out
}

const loadLocale = (code: Locale): Flat =>
  flatten(JSON.parse(readFileSync(join(localesDir, `${code}.json`), 'utf8')))

const locales = Object.fromEntries(localeCodes.map((code) => [code, loadLocale(code)])) as Record<Locale, Flat>

test('email-verification disabled copy exists in all three locales', () => {
  // 关闭邮箱验证时，登录页要给出「密码重置依赖邮箱验证」的指引，找回页与后端错误也要同一口径。
  const requiredKeys = ['auth.login.forgotDisabledHint', 'auth.forgot.disabled']
  for (const code of localeCodes) {
    for (const key of requiredKeys) {
      const text = locales[code][key]
      assert.ok(text && text.trim().length > 0, `${code} is missing ${key}`)
    }
    assert.ok(locales[code]['auth.login.forgotDisabledHint'].trim().length > 0, code)
  }
})

test('user locale bundles keep identical key sets', () => {
  const reference = Object.keys(locales['zh-CN']).sort()
  for (const code of localeCodes) {
    assert.deepEqual(Object.keys(locales[code]).sort(), reference, `${code} key set drifted from zh-CN`)
  }
})