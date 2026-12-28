// 后台「人工交付表单 manual_form_schema」的前端辅助：字段说明、一键示例、提交前「说人话」校验。
//
// 后端唯一事实源是 internal/modules/catalog/product/manualform/schema.go 的 parseManualFormSchema。
// 它对所有结构错误统一返回 ErrSchemaInvalid（接口只回 error.manual_form_schema_invalid），
// 管理员看到「操作失败：manual form schema invalid」根本不知道是哪个字段错了。
// 这里把同一套规则拆成「按字段、按原因」的可读错误，在提交前本地拦一道，
// 与后端判定保持一致——但**不新增后端契约、不改数据模型、不改接口**，只是把
// 后端已有的校验规则在前端复述给人看。

// 与后端 manualFormFieldKeyPattern 一致：小写字母 / 数字 / 下划线，1..64 位。
export const MANUAL_FIELD_KEY_PATTERN = /^[a-z0-9_]{1,64}$/

// 与后端 isSupportedManualFormType 一致。
export const SUPPORTED_MANUAL_FIELD_TYPES = [
  'text',
  'textarea',
  'phone',
  'email',
  'number',
  'select',
  'radio',
  'checkbox',
] as const

export type ManualFieldEditShape = {
  key: string
  type: string
  required: boolean
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  label: Record<string, any>
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  placeholder: Record<string, any>
  regex: string
  min: string
  max: string
  max_len: string
  options_text: string
}

// 一条可读校验错误：index 指向出错的字段（0 基），msgKey 是 admin i18n 里的键，params 供插值。
export interface ManualFieldIssue {
  index: number
  msgKey: string
  params?: Record<string, string | number>
}

const isChoiceType = (type: string): boolean =>
  type === 'select' || type === 'radio' || type === 'checkbox'

const parseOptions = (text: string): string[] =>
  String(text || '')
    .split(/\n|,/)
    .map((item) => item.trim())
    .filter(Boolean)

// 后端 compileManualFormRegex 接受两种写法：裸正则，或 /pattern/flags 字面量（flags 只认 i/m/s/g/u/y）。
//
// 这里只做「确定会撞后端」的保守拦截，不做完整正则等价校验：
// 后端最终由 Go 的 regexp（RE2）编译，反向引用与环视在 JS 里能编译、Go 里必然失败，
// 管理员却看不出来（保存成功、用户提交时才 400）——所以拦掉这些。
// 反过来「JS 编不过但 Go 能编」（如裸 `(?i)foo`）**不能**当错误，否则会误伤合法配置；
// 真正的语法错误仍由后端 ErrSchemaInvalid 兜住，这里的提示只是提前一步的人话版本。
const RE2_UNSUPPORTED = /\(\?[=!]|\(\?<[=!]|\(\?<[=!]|\\\d/

const regexCompiles = (raw: string): boolean => {
  const trimmed = raw.trim()
  if (!trimmed) return true
  let pattern = trimmed
  let flags = ''
  // /pattern/flags 形态
  if (trimmed.startsWith('/')) {
    let lastUnescapedSlash = -1
    for (let i = trimmed.length - 1; i > 0; i -= 1) {
      if (trimmed[i] !== '/') continue
      let backslashes = 0
      for (let j = i - 1; j >= 0 && trimmed[j] === '\\'; j -= 1) backslashes += 1
      if (backslashes % 2 === 0) {
        lastUnescapedSlash = i
        break
      }
    }
    if (lastUnescapedSlash < 0) return false
    pattern = trimmed.slice(1, lastUnescapedSlash)
    flags = trimmed.slice(lastUnescapedSlash + 1)
    for (const flag of flags) {
      if (!'gimsuy'.includes(flag)) return false
    }
  }
  return !RE2_UNSUPPORTED.test(pattern)
}

const isInteger = (value: string): boolean => {
  const n = Number(value)
  return Number.isFinite(n) && Number.isInteger(n)
}

// 提交前的整表校验。返回按字段排序的可读错误；空数组表示「与后端一致，可通过」。
export const validateManualFormFields = (fields: ManualFieldEditShape[]): ManualFieldIssue[] => {
  const issues: ManualFieldIssue[] = []
  const seenKeys = new Set<string>()

  fields.forEach((field, index) => {
    const key = String(field?.key || '').trim()
    const type = String(field?.type || '').trim()

    if (!key) {
      issues.push({ index, msgKey: 'manualFormErrorKeyEmpty' })
    } else if (!MANUAL_FIELD_KEY_PATTERN.test(key)) {
      issues.push({ index, msgKey: 'manualFormErrorKeyPattern', params: { key } })
    } else if (seenKeys.has(key)) {
      issues.push({ index, msgKey: 'manualFormErrorKeyDuplicate', params: { key } })
    }
    if (key) seenKeys.add(key)

    if (!type) {
      issues.push({ index, msgKey: 'manualFormErrorTypeEmpty' })
    } else if (!(SUPPORTED_MANUAL_FIELD_TYPES as readonly string[]).includes(type)) {
      issues.push({ index, msgKey: 'manualFormErrorTypeUnsupported', params: { type } })
    }

    if (isChoiceType(type) && parseOptions(field.options_text).length === 0) {
      issues.push({ index, msgKey: 'manualFormErrorOptionsRequired', params: { type } })
    }

    const regex = String(field?.regex || '').trim()
    if (regex && !regexCompiles(regex)) {
      issues.push({ index, msgKey: 'manualFormErrorRegexInvalid', params: { regex } })
    }

    const hasMin = field?.min !== '' && field?.min != null
    const hasMax = field?.max !== '' && field?.max != null
    if (hasMin && !Number.isFinite(Number(field.min))) {
      issues.push({ index, msgKey: 'manualFormErrorMinNotNumber' })
    }
    if (hasMax && !Number.isFinite(Number(field.max))) {
      issues.push({ index, msgKey: 'manualFormErrorMaxNotNumber' })
    }
    if (hasMin && hasMax && Number.isFinite(Number(field.min)) && Number.isFinite(Number(field.max)) && Number(field.min) > Number(field.max)) {
      issues.push({ index, msgKey: 'manualFormErrorMinMaxOrder' })
    }

    if (field?.max_len !== '' && field?.max_len != null) {
      const n = Number(field.max_len)
      if (!isInteger(String(field.max_len)) || n <= 0) {
        issues.push({ index, msgKey: 'manualFormErrorMaxLenInvalid' })
      }
    }
  })

  return issues
}

// 一键示例：与主人给的运营填法示例一致（contact / platform / note 三字段，三语）。
// 结构对齐后端 parseManualFormSchema，确保填进去就能通过后端校验。
export const buildManualFormExample = (): ManualFieldEditShape[] => [
  {
    key: 'contact',
    type: 'text',
    required: true,
    label: {
      'zh-CN': '联系方式（邮箱/微信/Telegram）',
      'zh-TW': '聯絡方式（信箱/微信/Telegram）',
      'en-US': 'Contact (email/WeChat/Telegram)',
    },
    placeholder: {
      'zh-CN': '例如 support@example.com 或 @yourtelegram',
      'zh-TW': '例如 support@example.com 或 @yourtelegram',
      'en-US': 'e.g. support@example.com or @yourtelegram',
    },
    regex: '',
    min: '',
    max: '',
    max_len: '128',
    options_text: '',
  },
  {
    key: 'platform',
    type: 'text',
    required: true,
    label: {
      'zh-CN': '需要的平台 / 型号 / 额度',
      'zh-TW': '需要的平台 / 型號 / 額度',
      'en-US': 'Platform / model / amount',
    },
    placeholder: {
      'zh-CN': '例如 Claude / GPT / TokenX ¥50',
      'zh-TW': '例如 Claude / GPT / TokenX ¥50',
      'en-US': 'e.g. Claude / GPT / TokenX ¥50',
    },
    regex: '',
    min: '',
    max: '',
    max_len: '128',
    options_text: '',
  },
  {
    key: 'note',
    type: 'textarea',
    required: false,
    label: { 'zh-CN': '备注', 'zh-TW': '備註', 'en-US': 'Note' },
    placeholder: {
      'zh-CN': '其它需求（选填）',
      'zh-TW': '其它需求（選填）',
      'en-US': 'Anything else (optional)',
    },
    regex: '',
    min: '',
    max: '',
    max_len: '500',
    options_text: '',
  },
]
