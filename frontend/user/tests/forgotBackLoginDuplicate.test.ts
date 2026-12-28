import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

// item 1086 · D9：找回密码页「返回登录」重复链接。
//
// 找回页在三种状态下渲染：正常表单、邮箱验证已关闭（verificationOff）、
// 站点配置不可用（configUnavailable）。修复前每个 Alert 里内嵌一份「返回登录」，
// 而页面底部又无条件渲染一份，导致两个提示态里出现两个文字完全相同的「返回登录」。
// 修法：只保留底部那一份入口，Alert 内不再放返回链接。
//
// 这条守卫按源码结构断言，防将来又把链接塞回 Alert：
//   1. 每个 Forgot 模板里指向 /auth/login 的 <router-link> 恰好 1 个（底部入口）；
//   2. 这 1 个必须落在 <Alert> 之外（不得内嵌进任一提示框）。
// 两个模板（classic views/ 与 vault templates/）都要过——改页面时容易只改一个。

const here = dirname(fileURLToPath(import.meta.url))
const srcDir = join(here, '..', 'src')

const FORGOT_FILES = [
  join(srcDir, 'views', 'auth', 'Forgot.vue'),
  join(srcDir, 'templates', 'vault', 'auth', 'Forgot.vue'),
]

// 去掉 HTML/模板注释，避免被注释掉的旧写法影响计数。
const stripComments = (text: string): string => text.replace(/<!--[\s\S]*?-->/g, '')

// 返回文件里每一段 <Alert ...>...</Alert> 的字符区间。
const alertSpans = (text: string): Array<[number, number]> => {
  const spans: Array<[number, number]> = []
  const re = /<Alert\b[\s\S]*?<\/Alert>/g
  let match: RegExpExecArray | null
  while ((match = re.exec(text)) !== null) {
    spans.push([match.index, match.index + match[0].length])
  }
  return spans
}

const insideAnySpan = (spans: Array<[number, number]>, offset: number): boolean =>
  spans.some(([start, end]) => offset >= start && offset < end)

// 找出所有「to=... /auth/login」的 router-link 锚点起始偏移（含 <router-link / <RouterLink）。
const loginLinkOffsets = (text: string): number[] => {
  const offsets: number[] = []
  const re = /<(?:router-link|RouterLink)\b[\s\S]*?\/auth\/login/g
  let match: RegExpExecArray | null
  while ((match = re.exec(text)) !== null) {
    offsets.push(match.index)
  }
  return offsets
}

for (const file of FORGOT_FILES) {
  const rel = file.slice(srcDir.length + 1).replace(/\\/g, '/')

  test(`D9: ${rel} 只有一个「返回登录」链接且不在 Alert 内`, () => {
    const text = stripComments(readFileSync(file, 'utf8'))
    const spans = alertSpans(text)
    const offsets = loginLinkOffsets(text)

    // 断言 1：全页指向 /auth/login 的 router-link 恰好一个。
    assert.equal(
      offsets.length,
      1,
      `${rel}: 期望 1 个「返回登录」链接，实际 ${offsets.length} 个（重复入口未被去除）`,
    )

    // 断言 2：那一个链接不得落在任何 <Alert> 里。
    const inAlert = offsets.filter((offset) => insideAnySpan(spans, offset))
    assert.equal(
      inAlert.length,
      0,
      `${rel}: 「返回登录」不应内嵌进提示框（会与底部入口重复），却有 ${inAlert.length} 个位于 <Alert> 内`,
    )
  })
}
