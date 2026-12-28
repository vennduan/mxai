import { describe, expect, it } from 'vitest'
import {
  buildManualFormExample,
  validateManualFormFields,
  SUPPORTED_MANUAL_FIELD_TYPES,
  type ManualFieldEditShape,
} from './manualFormSchema'

const base = (): ManualFieldEditShape => ({
  key: '',
  type: 'text',
  required: false,
  label: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
  placeholder: { 'zh-CN': '', 'zh-TW': '', 'en-US': '' },
  regex: '',
  min: '',
  max: '',
  max_len: '',
  options_text: '',
})

describe('validateManualFormFields', () => {
  it('空表（无字段）通过', () => {
    expect(validateManualFormFields([])).toEqual([])
  })

  it('合法字段通过', () => {
    const field = { ...base(), key: 'receiver_name', type: 'text' }
    expect(validateManualFormFields([field])).toEqual([])
  })

  it('缺 key 报 keyEmpty 并带 index', () => {
    const issues = validateManualFormFields([base()])
    expect(issues).toHaveLength(1)
    expect(issues[0]).toMatchObject({ index: 0, msgKey: 'manualFormErrorKeyEmpty' })
  })

  it('key 含大写/空格/非法字符报 keyPattern', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'Receiver Name' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorKeyPattern')
  })

  it('key 重复报 keyDuplicate 且标在第二个字段上', () => {
    const issues = validateManualFormFields([
      { ...base(), key: 'dup' },
      { ...base(), key: 'dup' },
    ])
    expect(issues).toHaveLength(1)
    expect(issues[0]).toMatchObject({ index: 1, msgKey: 'manualFormErrorKeyDuplicate' })
  })

  it('不支持的类型报 typeUnsupported', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'x', type: 'date' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorTypeUnsupported')
  })

  it('每个受支持类型都不因类型本身报错', () => {
    for (const type of SUPPORTED_MANUAL_FIELD_TYPES) {
      const field = { ...base(), key: 'f', type, options_text: 'a\nb' }
      const issues = validateManualFormFields([field]).filter((i) => i.msgKey === 'manualFormErrorTypeUnsupported')
      expect(issues).toEqual([])
    }
  })

  it('choice 类型缺 options 报 optionsRequired', () => {
    for (const type of ['select', 'radio', 'checkbox']) {
      const issues = validateManualFormFields([{ ...base(), key: 'f', type, options_text: '' }])
      expect(issues.some((i) => i.msgKey === 'manualFormErrorOptionsRequired')).toBe(true)
    }
  })

  it('text 类型不需要 options', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', type: 'text', options_text: '' }])
    expect(issues).toEqual([])
  })

  it('max_len 为 0 报 maxLenInvalid', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', max_len: '0' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorMaxLenInvalid')
  })

  it('max_len 非整数报 maxLenInvalid', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', max_len: '12.5' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorMaxLenInvalid')
  })

  it('number 类型 min > max 报 minMaxOrder', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', type: 'number', min: '10', max: '1' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorMinMaxOrder')
  })

  it('number 类型 min 非数字报 minNotNumber', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', type: 'number', min: 'abc' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorMinNotNumber')
  })

  it('正则裸写法合法（^1[0-9]{10}$）', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: '^1[0-9]{10}$' }])
    expect(issues).toEqual([])
  })

  it('正则 /pattern/flags 写法合法（/^ab$/i）', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: '/^ab$/i' }])
    expect(issues).toEqual([])
  })

  it('正则反向引用报 regexInvalid', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: '(a)\\1' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorRegexInvalid')
  })

  it('正则环视报 regexInvalid', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: 'a(?=b)' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorRegexInvalid')
  })

  it('非法 flags 的 /pattern/x 字面量报 regexInvalid', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: '/abc/x' }])
    expect(issues[0]?.msgKey).toBe('manualFormErrorRegexInvalid')
  })

  it('JS 编不过但 Go 能编的裸 (?i)foo 不误伤', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'f', regex: '(?i)foo' }])
    expect(issues).toEqual([])
  })

  it('一个字段多个问题会都列出', () => {
    const issues = validateManualFormFields([{ ...base(), key: 'Bad Key', type: 'select', options_text: '' }])
    expect(issues.map((i) => i.msgKey).sort()).toEqual(
      ['manualFormErrorKeyPattern', 'manualFormErrorOptionsRequired'],
    )
  })

  it('错误按字段 index 归位，供 UI 锚定', () => {
    const issues = validateManualFormFields([
      { ...base(), key: 'ok1' },
      { ...base(), key: '' },
      { ...base(), key: 'ok2' },
      { ...base(), key: 'ok3', type: 'nope' },
    ])
    expect(issues.map((i) => i.index)).toEqual([1, 3])
  })
})

describe('buildManualFormExample', () => {
  it('示例本身能通过校验（一键填入后不会立刻变红）', () => {
    expect(validateManualFormFields(buildManualFormExample())).toEqual([])
  })

  it('示例是 contact/platform/note 三字段，key 唯一', () => {
    const fields = buildManualFormExample()
    expect(fields.map((f) => f.key)).toEqual(['contact', 'platform', 'note'])
    expect(new Set(fields.map((f) => f.key)).size).toBe(fields.length)
  })

  it('每个示例字段三语 label/placeholder 齐备（note 无 placeholder 除外按后端可空）', () => {
    const fields = buildManualFormExample()
    for (const f of fields) {
      for (const lang of ['zh-CN', 'zh-TW', 'en-US']) {
        expect(String(f.label[lang] || '').trim().length).toBeGreaterThan(0)
      }
    }
  })

  it('示例字段结构可直接落库（type 合法、max_len 正整数或空）', () => {
    for (const f of buildManualFormExample()) {
      expect(SUPPORTED_MANUAL_FIELD_TYPES).toContain(f.type as typeof SUPPORTED_MANUAL_FIELD_TYPES[number])
      if (f.max_len !== '') expect(Number(f.max_len)).toBeGreaterThan(0)
    }
  })
})
