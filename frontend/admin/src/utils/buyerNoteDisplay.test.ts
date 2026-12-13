import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

// vitest 环境下 new URL('../...', import.meta.url) 在 Windows 盘符路径上会抛
// 「URL must be of scheme file」，改用 dirname + join（与 user 端测试同一套构造）。
const here = dirname(fileURLToPath(import.meta.url))
const dialog = readFileSync(
  join(here, '..', 'views', 'admin', 'components', 'OrderDetailDialog.vue'),
  'utf8',
)
const template = dialog.match(/<template>([\s\S]*)<\/template>/)?.[1] ?? ''

describe('admin order detail buyer note', () => {
  it('renders buyer_note as text and never via v-html', () => {
    expect(template).toMatch(/\{\{\s*selectedOrder\.buyer_note\s*\}\}/)
    expect(template).not.toMatch(/v-html[^>]*buyer_note/)
    expect(template).toMatch(/t\('admin\.orders\.detailBuyerNote'\)/)
  })
})
