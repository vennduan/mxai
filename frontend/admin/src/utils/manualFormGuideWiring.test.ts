import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

// §S-MANUALFORM 接线守卫（item 1086 ③）。
//
// manualFormSchema.test.ts 只证明「校验器 / 示例」本身正确；这里证明三件事在源码层真的接上了：
//   1. 校验器发出的每个 msgKey 在后台三语 i18n 里都存在（漏一种语言 → 界面显示裸 key）；
//   2. ProductEditModal.vue 真的渲染了「怎么填」引导、绑定了「填入示例」、并按字段显示人话错误；
//   3. 保存前真的会拦（handleSubmit 里引用了 manualFormIssues）。
// 这些都是源码结构断言：删掉任一接线，对应用例即红，且能看到具体断言消息。

const here = dirname(fileURLToPath(import.meta.url))
const modalSource = readFileSync(join(here, '..', 'views', 'admin', 'components', 'ProductEditModal.vue'), 'utf8')
const i18nSource = readFileSync(join(here, '..', 'i18n', 'index.ts'), 'utf8')
const utilSource = readFileSync(join(here, 'manualFormSchema.ts'), 'utf8')

// 去掉 // 行注释与 /* */ 块注释，避免注释里提到的键名造成假通过。
const stripComments = (src: string): string =>
  src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '')

const utilCode = stripComments(utilSource)
const modalCode = stripComments(modalSource)
const i18nCode = stripComments(i18nSource)

const emittedKeys = [...utilCode.matchAll(/msgKey:\s*'([A-Za-z0-9_]+)'/g)].map((m) => m[1] as string)

const localeBlocks = (code: string): Record<string, string> => {
  const out: Record<string, string> = {}
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const start = code.indexOf(`'${locale}': {`)
    expect(start, `i18n 里找不到 ${locale} 区块`).toBeGreaterThan(-1)
    const next = locale === 'en-US' ? code.length : code.indexOf(`'${locale === 'zh-CN' ? 'zh-TW' : 'en-US'}': {`)
    out[locale] = code.slice(start, next > start ? next : code.length)
  }
  return out
}

describe('§S-MANUALFORM 接线', () => {
  it('校验器至少发出 8 种人话错误键', () => {
    expect(emittedKeys.length).toBeGreaterThanOrEqual(8)
    expect(new Set(emittedKeys).size).toBe(emittedKeys.length)
  })

  it('每个 msgKey 在后台三语 i18n 都已补齐', () => {
    const blocks = localeBlocks(i18nCode)
    for (const key of emittedKeys) {
      for (const [locale, block] of Object.entries(blocks)) {
        expect(block, `${locale} 缺少 ${key}`).toContain(`${key}: `)
      }
    }
  })

  it('引导文案键（说明 / 错误解释）三语齐备', () => {
    const blocks = localeBlocks(i18nCode)
    for (const key of ['manualFormGuideTitle', 'manualFormGuideBody', 'manualFormGuideErrors', 'manualFormFillExample', 'manualFormFillExampleConfirm', 'manualFormErrorSummary']) {
      for (const [locale, block] of Object.entries(blocks)) {
        expect(block, `${locale} 缺少 ${key}`).toContain(`${key}: `)
      }
    }
  })

  it('ProductEditModal 渲染引导块并绑定示例按钮', () => {
    expect(modalCode).toContain('manualFormGuideTitle')
    expect(modalCode).toContain('manualFormGuideBody')
    expect(modalCode).toContain('manualFormGuideErrors')
    expect(modalCode).toContain('manualFormFillExample')
    expect(modalCode).toContain('fillManualFormExample')
    expect(modalCode).toContain('buildManualFormExample')
  })

  it('ProductEditModal 按字段显示人话错误，且保存前有拦截', () => {
    expect(modalCode).toContain('manualFormIssuesFor')
    expect(modalCode).toContain('validateManualFormFields')
    // 有错就不发请求：handleSubmit 里先置 touched 再早退。
    expect(modalCode).toMatch(/manualFormTouched\.value = true\s*\n\s*if \(manualFormIssues\.value\.length > 0\) \{/)
    expect(modalCode).toContain('manualFormErrorSummary')
  })

  it('一键示例覆盖 contact/platform/note 且三语 label 齐', () => {
    const example = buildExampleKeysFromSource()
    expect(example.keys).toEqual(['contact', 'platform', 'note'])
    expect(example.labelLangCount).toEqual([3, 3, 3])
  })
})

// 直接从 util 源码取示例字段（不 import，避免与 vitest 的 TS 解析路径耦合）。
function buildExampleKeysFromSource(): { keys: string[]; labelLangCount: number[] } {
  const body = utilCode.slice(utilCode.indexOf('buildManualFormExample'))
  const keys = [...body.matchAll(/key:\s*'([a-z_]+)'/g)].map((m) => m[1] as string)
  const labelLangCount = [...body.matchAll(/label:\s*\{([^}]*)\}/g)].map((m) => (m[1] as string).match(/'zh-CN'|'zh-TW'|'en-US'/g)?.length ?? 0)
  return { keys, labelLangCount }
}
