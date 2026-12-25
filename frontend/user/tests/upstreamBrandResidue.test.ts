import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join, relative, sep } from 'node:path'

// item 920：前台（frontend/user）不得再出现上游出厂品牌 Dujiao-Next / D&N / D&J 与上游仓库地址。
//
// 允许存在的例外：本地存储键名 __dujiao*（纯内部键，早于本条就已存在，不对外展示）。

const here = dirname(fileURLToPath(import.meta.url))
const root = join(here, '..')

const BRAND_PATTERN = /Dujiao-Next|dujiao-next|D&N|D&J/g

// 内部键名：与上游同名前缀但不是品牌展示，剔除后再检查
const ALLOWED_TOKENS = [
  '__dujiaoUserTelegramLogin',
  '__dujiaoSecurityTelegramBind',
]

const listFiles = (dir: string): string[] => {
  const out: string[] = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) {
      out.push(...listFiles(full))
      continue
    }
    if (!/\.(ts|vue|json)$/.test(entry)) continue
    out.push(full)
  }
  return out
}

const stripAllowed = (src: string): string => {
  let out = src
  for (const token of ALLOWED_TOKENS) {
    out = out.split(token).join('')
  }
  return out
}

test('前台源码与文案里不再出现上游出厂品牌', () => {
  const files = listFiles(join(root, 'src'))
  const offenders: string[] = []

  for (const file of files) {
    const src = stripAllowed(readFileSync(file, 'utf-8'))
    const matches = src.match(BRAND_PATTERN)
    if (matches) {
      offenders.push(`${relative(root, file).split(sep).join('/')}：${matches.join(', ')}`)
    }
  }

  assert.deepEqual(offenders, [], `前台仍残留上游品牌：\n${offenders.join('\n')}`)
})

test('三语首页 hero 兜底标题与 siteName 一致，且没有 about 死键块', () => {
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const messages = JSON.parse(
      readFileSync(join(root, 'src', 'i18n', 'locales', `${locale}.json`), 'utf-8'),
    )
    assert.equal(messages.home.hero.title, messages.common.siteName, `${locale} hero 兜底标题与站点名不一致`)
    assert.equal('about' in messages, false, `${locale} 仍保留未使用的 about 文案块`)
  }
})
