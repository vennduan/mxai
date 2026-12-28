import { reactive, computed } from 'vue'
import i18n from '@/i18n'

export type ValidationRule = (value: unknown) => string | true

const t = (key: string, params?: Record<string, number | string>): string =>
  (params ? i18n.global.t(key, params) : i18n.global.t(key)) as string

/** Built-in rule factories.
 *
 * 默认文案走 i18n（common.validation.*），三语随后台界面语言切换；
 * 调用方显式传入 msg 时仍以传入值为准。
 */
export const rules = {
  required: (msg?: string): ValidationRule =>
    (v) => {
      const message = msg ?? t('common.validation.required')
      if (v === null || v === undefined || v === '') return message
      if (Array.isArray(v) && v.length === 0) return message
      return true
    },

  minLength: (min: number, msg?: string): ValidationRule =>
    (v) => {
      if (typeof v === 'string' && v.length < min)
        return msg ?? t('common.validation.minLength', { min })
      return true
    },

  maxLength: (max: number, msg?: string): ValidationRule =>
    (v) => {
      if (typeof v === 'string' && v.length > max)
        return msg ?? t('common.validation.maxLength', { max })
      return true
    },

  min: (min: number, msg?: string): ValidationRule =>
    (v) => {
      const n = Number(v)
      if (!Number.isNaN(n) && n < min) return msg ?? t('common.validation.min', { min })
      return true
    },

  max: (max: number, msg?: string): ValidationRule =>
    (v) => {
      const n = Number(v)
      if (!Number.isNaN(n) && n > max) return msg ?? t('common.validation.max', { max })
      return true
    },

  email: (msg?: string): ValidationRule =>
    (v) => {
      if (typeof v === 'string' && v && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v))
        return msg ?? t('common.validation.email')
      return true
    },

  url: (msg?: string): ValidationRule =>
    (v) => {
      if (typeof v !== 'string' || !v) return true
      try {
        new URL(v)
        return true
      } catch {
        return msg ?? t('common.validation.url')
      }
    },

  numeric: (msg?: string): ValidationRule =>
    (v) => {
      if (v === '' || v === null || v === undefined) return true
      if (Number.isNaN(Number(v))) return msg ?? t('common.validation.numeric')
      return true
    },
}

export interface FieldSchema {
  [field: string]: ValidationRule[]
}

export function useFormValidation<T extends Record<string, unknown>>(
  schema: FieldSchema
) {
  const errors = reactive<Record<string, string>>({})

  const validateField = (field: string, value: unknown): boolean => {
    const fieldRules = schema[field]
    if (!fieldRules) return true
    for (const rule of fieldRules) {
      const result = rule(value)
      if (result !== true) {
        errors[field] = result
        return false
      }
    }
    errors[field] = ''
    return true
  }

  const validate = (data: T): boolean => {
    let valid = true
    for (const field of Object.keys(schema)) {
      const value = data[field]
      const fieldRules = schema[field]
      if (!fieldRules) continue
      let fieldValid = true
      for (const rule of fieldRules) {
        const result = rule(value)
        if (result !== true) {
          errors[field] = result
          fieldValid = false
          valid = false
          break
        }
      }
      if (fieldValid) {
        errors[field] = ''
      }
    }
    return valid
  }

  const clearErrors = () => {
    for (const key of Object.keys(errors)) {
      errors[key] = ''
    }
  }

  const hasErrors = computed(() =>
    Object.values(errors).some((e) => e !== '' && e !== undefined)
  )

  return {
    errors,
    validate,
    validateField,
    clearErrors,
    hasErrors,
  }
}
