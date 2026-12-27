import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join, relative, sep } from 'node:path'

// item 884：把「用户可见的硬编码中文」收进 i18n 层，并加一条守卫测试防复发。
//
// 扫描口径（review 时按这段核对「什么算硬编码」）：
//  1. 扫描范围：
//     - 前台 src/stores 整目录（store 层是这次收口的范围，userProfile.ts 就在这里）；
//     - 后台 src/components 整目录（FileInput / ImageCaptcha 这类公共组件在这里）；
//     - 后台 src/views/admin/Payments.vue（本条改到的后台视图）。
//     - 后台 src/views/admin/Authz.vue（组件内建的多语言表已迁移到全局 i18n，不再扫它）。

//  2. 排除注释：JS 行注释 //、块注释 /* */、模板注释 <!-- -->。
//  3. 排除 console.* 调用里的文案：只进日志，不进界面。
//  4. 排除测试文件（*.test.ts）。
//  5. 排除 i18n 资源文件（src/i18n/locales/*.json、src/i18n/index.ts）：它们是译文本体，不是硬编码。
//  6. 剩下的一切 CJK 字符都算「用户可见的硬编码中文」，必须为 0。
//     刻意不做「这串中文该不该翻译」的判断：只要出现在源码里就是硬编码。
//
// 例外（写死理由，不是风格偏好）：后台 ComplianceAckDialog.vue / ComplianceAckedBadge.vue
// 的合规声明文本按「段」拆分上传，后端按中文字符数校验段长（见该文件的 MAXLENGTHS
// 与段 3a/3b 拆分注释），换语言或改写会直接破掉长度校验与分段协议，因此不许动。

const here = dirname(fileURLToPath(import.meta.url))
const repoRoot = join(here, '..', '..', '..')

const CJK = /[一-鿿]/

const ADMIN_COMPLIANCE_EXEMPT = [
  'ComplianceAckDialog.vue',
  'ComplianceAckedBadge.vue',
]

// i18n 资源文件：译文本体，不是硬编码
const isI18nResource = (relPath: string) =>
  relPath.includes('/i18n/locales/') || relPath.endsWith('/i18n/index.ts')

const listFiles = (dir: string, exempt: string[] = []): string[] => {
  const out: string[] = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) {
      out.push(...listFiles(full, exempt))
      continue
    }
    if (!/\.(ts|vue)$/.test(entry)) continue
    if (entry.endsWith('.test.ts')) continue
    if (exempt.includes(entry)) continue
    if (isI18nResource(full.split(sep).join('/'))) continue
    out.push(full)
  }
  return out
}

const maskRange = (chars: string[], start: number, end: number) => {
  for (let i = Math.max(start, 0); i < Math.min(end, chars.length); i += 1) {
    if (chars[i] !== '\n') chars[i] = ' '
  }
}

// 掩掉 JS 行注释与块注释；字符串 / 模板字符串里的内容原样保留——那些正是用户可见文案。
const maskJsComments = (src: string): string => {
  const chars = src.split('')
  const n = chars.length
  let i = 0
  let state: 'code' | 'line' | 'block' | 'sq' | 'dq' | 'tpl' = 'code'
  while (i < n) {
    const ch = chars[i]
    const next = i + 1 < n ? chars[i + 1] : ''
    if (state === 'code') {
      if (ch === '/' && next === '/') {
        // 行注释只到本行结尾（不能把后面整份文件都掩掉）
        const nl = src.indexOf('\n', i)
        const stop = nl < 0 ? n : nl
        maskRange(chars, i, stop)
        i = stop
        continue
      }
      if (ch === '/' && next === '*') {
        const end = src.indexOf('*/', i + 2)
        const stop = end < 0 ? n : end + 2
        maskRange(chars, i, stop)
        i = stop
        continue
      }
      if (ch === "'") { state = 'sq'; i += 1; continue }
      if (ch === '"') { state = 'dq'; i += 1; continue }
      if (ch === '`') { state = 'tpl'; i += 1; continue }
      i += 1
      continue
    }
    if (state === 'line') { if (ch === '\n') state = 'code'; i += 1; continue }
    if (state === 'block') {
      if (ch === '*' && next === '/') { state = 'code'; i += 2; continue }
      i += 1
      continue
    }
    if (state === 'sq' || state === 'dq') {
      if (ch === '\\') { i += 2; continue }
      if ((state === 'sq' && ch === "'") || (state === 'dq' && ch === '"')) state = 'code'
      i += 1
      continue
    }
    if (state === 'tpl') {
      if (ch === '\\') { i += 2; continue }
      if (ch === '`') state = 'code'
      i += 1
    }
  }
  return chars.join('')
}

const maskHtmlComments = (src: string): string => {
  const chars = src.split('')
  let idx = 0
  while (idx < src.length) {
    const start = src.indexOf('<!--', idx)
    if (start < 0) break
    const end = src.indexOf('-->', start + 4)
    const stop = end < 0 ? src.length : end + 3
    maskRange(chars, start, stop)
    idx = stop
  }
  return chars.join('')
}

// 掩掉 console.xxx(...) 的实参：只进日志的文案不算用户可见文案。
const maskConsoleCalls = (src: string): string => {
  const chars = src.split('')
  const re = /console\s*\.\s*\w+\s*\(/g
  let match: RegExpExecArray | null
  while ((match = re.exec(src)) !== null) {
    const open = match.index + match[0].length - 1
    let depth = 0
    let i = open
    for (; i < src.length; i += 1) {
      if (src[i] === '(') depth += 1
      else if (src[i] === ')') {
        depth -= 1
        if (depth === 0) break
      }
    }
    const stop = Math.min(i + 1, src.length)
    maskRange(chars, match.index, stop)
    re.lastIndex = stop
  }
  return chars.join('')
}

// .vue 文件：脚本段按 JS 规则掩注释，模板段只掩 HTML 注释（模板里的中文是可见文案，必须保留）。
// .ts/.js 文件：整份按 JS 规则掩注释。
const maskComments = (src: string, isVue: boolean): string => {
  if (!isVue) return maskJsComments(src)
  const chars = src.split('')
  const re = /<script[^>]*>/g
  let match: RegExpExecArray | null
  while ((match = re.exec(src)) !== null) {
    const bodyStart = match.index + match[0].length
    const close = src.indexOf('</script>', bodyStart)
    const bodyEnd = close < 0 ? src.length : close
    const masked = maskJsComments(src.slice(bodyStart, bodyEnd))
    for (let i = 0; i < bodyEnd - bodyStart; i += 1) chars[bodyStart + i] = masked[i]
    re.lastIndex = bodyEnd
  }
  return maskHtmlComments(chars.join(''))
}

const findHardcodedChinese = (src: string): Array<{ line: number; text: string }> => {
  const masked = maskConsoleCalls(maskComments(src, src.includes('<script')))
  const hits: Array<{ line: number; text: string }> = []
  masked.split(/\r?\n/).forEach((line, index) => {
    if (CJK.test(line)) hits.push({ line: index + 1, text: line.trim() })
  })
  return hits
}

const scanTargets = (): string[] => [
  ...listFiles(join(repoRoot, 'frontend', 'user', 'src', 'stores')),
  ...listFiles(join(repoRoot, 'frontend', 'admin', 'src', 'components'), ADMIN_COMPLIANCE_EXEMPT),
  join(repoRoot, 'frontend', 'admin', 'src', 'views', 'admin', 'Payments.vue'),
  join(repoRoot, 'frontend', 'admin', 'src', 'views', 'admin', 'Authz.vue'),
  join(repoRoot, 'frontend', 'admin', 'src', 'views', 'admin', 'Authz.vue'),
  join(repoRoot, 'frontend', 'admin', 'src', 'views', 'admin', 'Authz.vue'),
]

test('用户可见的硬编码中文已清零（user store + admin 组件）', () => {
  const files = scanTargets()
  assert.ok(files.length > 0, '扫描目标为空，检查路径是否写错')

  const offenders: string[] = []
  for (const file of files) {
    const hits = findHardcodedChinese(readFileSync(file, 'utf8'))
    for (const hit of hits) {
      const rel = relative(repoRoot, file).split(sep).join('/')
      offenders.push(`${rel}:${hit.line}: ${hit.text}`)
    }
  }
  assert.deepEqual(
    offenders,
    [],
    `以下位置出现用户可见的硬编码中文，应改走 i18n：\n${offenders.join('\n')}`,
  )
})

const flatten = (value: unknown, prefix = ''): string[] => {
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    return Object.entries(value as Record<string, unknown>).flatMap(([key, child]) =>
      flatten(child, prefix ? `${prefix}.${key}` : key),
    )
  }
  return [prefix]
}

// 后台语言包是内联在 index.ts 里的对象字面量（不是 JSON 文件），
// 这里按括号配平把 const messages = {...} 抠出来求值，避免依赖后台的构建期能力。
const readAdminMessages = (): Record<string, unknown> => {
  const src = readFileSync(join(repoRoot, 'frontend', 'admin', 'src', 'i18n', 'index.ts'), 'utf8')
  const marker = 'const messages = '
  const start = src.indexOf(marker)
  assert.ok(start >= 0, '后台 i18n/index.ts 里找不到 const messages')
  const open = src.indexOf('{', start + marker.length)
  let depth = 0
  let i = open
  let state: 'code' | 'sq' | 'dq' | 'tpl' | 'line' | 'block' = 'code'
  for (; i < src.length; i += 1) {
    const ch = src[i]
    const next = i + 1 < src.length ? src[i + 1] : ''
    if (state === 'code') {
      // 对象字面量里可能有 // 与 /* */ 注释，配平时必须跳过，
      // 否则注释里的括号或撇号会把配平算歪。
      if (ch === '/' && next === '/') { state = 'line'; i += 1; continue }
      if (ch === '/' && next === '*') { state = 'block'; i += 1; continue }
      if (ch === "'") { state = 'sq'; continue }
      if (ch === '"') { state = 'dq'; continue }
      if (ch === '`') { state = 'tpl'; continue }
      if (ch === '{') depth += 1
      else if (ch === '}') {
        depth -= 1
        if (depth === 0) break
      }
      continue
    }
    if (state === 'line') { if (ch === '\n') state = 'code'; continue }
    if (state === 'block') {
      if (ch === '*' && next === '/') { state = 'code'; i += 1 }
      continue
    }
    if (ch === '\\') { i += 1; continue }
    if ((state === 'sq' && ch === "'") || (state === 'dq' && ch === '"') || (state === 'tpl' && ch === '`')) {
      state = 'code'
    }
  }
  assert.ok(depth === 0, '后台 i18n/index.ts 的 messages 对象字面量解析失败')
  const literal = src.slice(open, i + 1)
  // eslint-disable-next-line no-new-func
  return new Function(`return (${literal})`)() as Record<string, unknown>
}

test('前台三语 locale 的 key 集合完全一致', () => {
  const localeDir = join(repoRoot, 'frontend', 'user', 'src', 'i18n', 'locales')
  const read = (code: string) => JSON.parse(readFileSync(join(localeDir, `${code}.json`), 'utf8'))

  const reference = flatten(read('zh-CN')).sort()
  assert.ok(reference.length > 0, 'zh-CN 语言包为空')
  for (const code of ['zh-TW', 'en-US']) {
    assert.deepEqual(
      flatten(read(code)).sort(),
      reference,
      `${code} 的 key 集合与 zh-CN 不一致`,
    )
  }
})

test('后台三语 locale 的 leaf key 集合完全一致', () => {
  const messages = readAdminMessages()
  const codes = ['zh-CN', 'zh-TW', 'en-US']
  const sets = codes.map((code) => new Set(flatten(messages[code])))
  const reference = sets[0]
  // 断言规模而不是只看集合相等：万一字面量解析被截断，三方会「一起变空」而假绿
  assert.ok(reference.size > 3000, `后台语言包解析结果异常偏少：${reference.size}`)
  for (let i = 1; i < sets.length; i += 1) {
    const missing = [...reference].filter((key) => !sets[i].has(key))
    const extra = [...sets[i]].filter((key) => !reference.has(key))
    assert.deepEqual({ missing, extra }, { missing: [], extra: [] }, '后台三语 key 集合不一致')
  }
})

test('本次新增的 i18n key 三语齐全', () => {
  const localeDir = join(repoRoot, 'frontend', 'user', 'src', 'i18n', 'locales')
  const userKeys = [
    'userProfile.errors.loadFailed',
    'userProfile.errors.saveFailed',
    'userProfile.errors.sendCodeFailed',
    'userProfile.errors.changeEmailFailed',
    'userProfile.errors.changePasswordFailed',
    'userProfile.errors.loadTelegramBindingFailed',
    'userProfile.errors.bindTelegramFailed',
    'userProfile.errors.unbindTelegramFailed',
    'userProfile.errors.loadGoogleBindingFailed',
    'userProfile.errors.bindGoogleFailed',
    'userProfile.errors.unbindGoogleFailed',
  ]
  for (const code of ['zh-CN', 'zh-TW', 'en-US']) {
    const messages = JSON.parse(readFileSync(join(localeDir, `${code}.json`), 'utf8'))
    const flat = new Set(flatten(messages))
    for (const key of userKeys) {
      assert.ok(flat.has(key), `${code} 缺少 ${key}`)
    }
  }

  const adminMessages = readAdminMessages()
  const adminKeys = [
    'admin.fileInput.selectFile',
    'admin.fileInput.selectedFiles',
    'admin.imageCaptcha.refreshing',
    'admin.imageCaptcha.change',
    'admin.imageCaptcha.placeholder',
    'admin.payments.filterChannelTypeAll',
  ]
  for (const code of ['zh-CN', 'zh-TW', 'en-US']) {
    const flat = new Set(flatten(adminMessages[code]))
    for (const key of adminKeys) {
      assert.ok(flat.has(key), `${code} 缺少 ${key}`)
    }
  }
})
