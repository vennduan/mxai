import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

// 后台（admin）不得再出现上游出厂品牌 Dujiao-Next / D&J、上游站点与上游仓库地址。
//
// 与前台守卫 frontend/user/tests/upstreamBrandResidue.test.ts 是两套独立守卫：
// 那套只扫 frontend/user/src，覆盖不到后台；本套只扫 frontend/admin。
//
// 允许存在的例外（逐条写明原因，不要随手扩大）：
//  1. compliance.dialog.section1~3Body —— 合规声明是法务文案，等主人给口径后再改；
//     改完请同步删掉下面 SKIP_LINE 规则。
//  2. views/admin/TelegramBot.vue —— 上游付费服务入口，等主人确认是否继续指向上游。
//  3. utils/releaseNotes.test.ts —— 纯测试夹具里的示例 URL，不会展示给任何人。

const here = dirname(fileURLToPath(import.meta.url))
const adminRoot = join(here, '..', '..')

// 小写裸词（`dujiao-next`）上次就是从 site-connections 的协议标签漏进来的（2026-12-27
// 已改为当前部署体名 `mxai`）：大误、URL、仓库地址和同形词都照扫，漏掉一头就是下次漏洞。
const BRAND_PATTERN = /Dujiao-Next|D&J|dujiao-next|dujiao-next\.com|github\.com\/dujiao-next/g

const ALLOWED_FILES = new Set([
  'src/views/admin/TelegramBot.vue',
  'src/utils/releaseNotes.test.ts',
])

const SKIP_LINE = /^\s*section[123]Body:/

const listFiles = (dir: string): string[] => {
  const out: string[] = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) {
      out.push(...listFiles(full))
      continue
    }
    if (!/\.(ts|vue|json|html)$/.test(entry)) continue
    out.push(full)
  }
  return out
}

describe('后台源码里不再出现上游出厂品牌', () => {
  it('src 与 index.html 只剩白名单内的合规法务文案', () => {
    const files = [
      ...listFiles(join(adminRoot, 'src')),
      join(adminRoot, 'index.html'),
    ]

    const offenders: string[] = []
    for (const file of files) {
      const rel = relative(adminRoot, file).split(sep).join('/')
      if (rel === 'src/utils/upstreamBrandResidue.test.ts') continue
      if (ALLOWED_FILES.has(rel)) continue

      const src = readFileSync(file, 'utf-8')
      src.split('\n').forEach((line, idx) => {
        if (SKIP_LINE.test(line)) return
        const matches = line.match(BRAND_PATTERN)
        if (matches) {
          offenders.push(`${rel}:${idx + 1}：${matches.join(', ')}`)
        }
      })
    }

    expect(offenders).toEqual([])
  })
})
