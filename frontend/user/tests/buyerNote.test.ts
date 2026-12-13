import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const srcRoot = join(here, '..')
const read = (relative: string) => readFileSync(join(srcRoot, relative), 'utf8')

// 买家留言是任意访客输入：下单入口必须带 buyer_note，展示端必须文本插值，禁止 v-html。
// 公告/博客等运营富文本用 v-html + processHtmlForDisplay，与留言不是同一威胁模型。

test('两个结算模板都提供买家留言输入并带上限提示', () => {
  for (const view of ['src/views/Checkout.vue', 'src/templates/vault/Checkout.vue']) {
    const source = read(view)
    assert.match(source, /v-model="buyerNote"/, `${view} should bind buyerNote input`)
    assert.match(source, /t\('checkout\.buyerNoteTitle'\)/, `${view} should label the note section`)
    assert.match(source, /buyerNoteTooLong/, `${view} should surface the too-long hint`)
  }
})

test('下单 payload 携带 buyer_note 且受长度拦截', () => {
  const composable = read('src/composables/useCheckout.ts')
  assert.match(composable, /buyer_note: buyerNoteTrimmed\.value \|\| undefined/, 'payload should carry buyer_note')
  assert.match(composable, /if \(buyerNoteTooLong\.value\) return false/, 'canSubmit must block overlong note')
  assert.match(composable, /Array\.from\(buyerNoteTrimmed\.value\)\.length/, 'length must count code points like backend runes')
})

test('四处订单详情展示都用文本插值渲染买家留言，绝不 v-html', () => {
  const views = [
    'src/views/OrderDetail.vue',
    'src/views/GuestOrderDetail.vue',
    'src/templates/vault/components/VaultOrderBody.vue',
  ]
  let interpolationCount = 0
  for (const view of views) {
    const source = read(view)
    assert.match(source, /\{\{\s*order\.buyer_note\s*\}\}/, `${view} should render buyer_note as text`)
    // buyer_note 只能出现在文本插值里，任何 v-html 绑定都不许引用它
    assert.doesNotMatch(source, /v-html[^>]*buyer_note/, `${view} must not render buyer_note via v-html`)
    interpolationCount += 1
  }
  assert.equal(interpolationCount, 3)
  // vault 的两个详情页共用 VaultOrderBody，确认两条路由都走它
  for (const view of ['src/templates/vault/OrderDetail.vue', 'src/templates/vault/GuestOrderDetail.vue']) {
    assert.match(read(view), /VaultOrderBody/, `${view} should reuse VaultOrderBody for buyer note display`)
  }
})

test('三语 locale 均补齐买家留言文案', () => {
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const flat = flatten(JSON.parse(read(`src/i18n/locales/${locale}.json`)))
    for (const key of ['checkout.buyerNoteTitle', 'checkout.buyerNotePlaceholder', 'checkout.buyerNoteHint', 'checkout.buyerNoteTooLong', 'orderDetail.buyerNoteTitle']) {
      assert.ok((flat[key] ?? '').trim().length > 0, `${locale} missing ${key}`)
    }
  }
})

function flatten(value: unknown, prefix = ''): Record<string, string> {
  const out: Record<string, string> = {}
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    for (const [k, child] of Object.entries(value as Record<string, unknown>)) {
      Object.assign(out, flatten(child, prefix ? `${prefix}.${k}` : k))
    }
    return out
  }
  if (typeof value === 'string') out[prefix] = value
  return out
}
