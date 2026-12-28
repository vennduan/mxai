import { describe, expect, it } from 'vitest'
import i18n from '@/i18n'
import { rules, useFormValidation } from './useFormValidation'

// 回归：
// 1) 内置规则默认文案必须走 i18n（曾硬编码英文，切中文界面仍显示 "This field is required"）；
// 2) validateField 校验通过时必须返回 true（原实现恒为 false）。

describe('useFormValidation 内置规则 i18n 化', () => {
  it('required 默认文案跟随当前语言', () => {
    i18n.global.locale.value = 'zh-CN'
    expect(rules.required()(null)).toBe('此项为必填')
    i18n.global.locale.value = 'zh-TW'
    expect(rules.required()('')).toBe('此項為必填')
    i18n.global.locale.value = 'en-US'
    expect(rules.required()(undefined)).toBe('This field is required')
    // 显式传入 msg 时保持原行为
    expect(rules.required('custom')('')).toBe('custom')
  })

  it('email / numeric / min / max / minLength / maxLength 默认文案已本地化', () => {
    i18n.global.locale.value = 'zh-CN'
    expect(rules.email()('not-an-email')).toBe('邮箱格式不正确')
    expect(rules.numeric()('abc')).toBe('请输入数字')
    expect(rules.min(5)('3')).toBe('不能小于 5')
    expect(rules.max(5)('9')).toBe('不能大于 5')
    expect(rules.minLength(3)('ab')).toBe('至少需要 3 个字符')
    expect(rules.maxLength(2)('abc')).toBe('最多允许 2 个字符')
  })

  it('validateField 通过返回 true、失败返回 false 并写入错误', () => {
    i18n.global.locale.value = 'zh-CN'
    const { errors, validateField } = useFormValidation({
      name: [rules.required()],
    })
    expect(validateField('name', 'ok')).toBe(true)
    expect(errors.name).toBe('')
    expect(validateField('name', '')).toBe(false)
    expect(errors.name).toBe('此项为必填')
    // 未定义规则字段直接通过
    expect(validateField('unknown', '')).toBe(true)
  })

  it('validate 行为不变', () => {
    i18n.global.locale.value = 'zh-CN'
    const { errors, validate } = useFormValidation({
      a: [rules.required()],
      b: [rules.email()],
    })
    expect(validate({ a: 'x', b: 'y' })).toBe(false)
    expect(errors.a).toBe('')
    expect(errors.b).toBe('邮箱格式不正确')
    expect(validate({ a: 'x', b: 'm@l.co' })).toBe(true)
    expect(errors.b).toBe('')
  })
})
