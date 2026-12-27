/**
 * 后台设置表单的布尔取值口径（item 1047 / 端到端测试缺陷 D4）。
 *
 * 背景：后台「站点设置」页此前用 `raw !== false` 归一化开关回显，而后端
 * `GET /api/v1/admin/settings?key=...` 在该配置从未保存过时返回 `{}`
 * （internal/modules/settings/transport/http/admin_handler.go 的 Get：
 * value == nil 时 response.Success(c, gin.H{})），字段因此是 undefined。
 * `undefined !== false` 为 true，于是「出厂未配置」在表单里被当成「已打开」，
 * 下一次「保存更改」把这个前端臆造的 true 原样写回后端——用户没碰过开关，
 * 行为却变了。最要命的是 email_verification_enabled：后端默认是 false
 * （internal/modules/settings/application/site_normalize.go 的
 * normalizeRegistrationSetting），被翻转成 true 后若 SMTP 仍是占位配置，
 * 顾客注册会直接卡在「验证码错误 / 邮件服务未配置」。
 *
 * 规则：取值口径一律以后端默认为准。
 * - 字段缺失（undefined / null，即从未保存过）→ 回落该字段在后端的默认值；
 * - 显式布尔值 → 原样采纳（未显式打开就是 false，显式打开才是 true）；
 * - 字符串 / 数字等历史脏值 → 按后端 settingsvalue.ParseBool / ReadBool 的
 *   口径解析，解析不出再回落后端默认值。
 * 前端不得凭空把 undefined 当 true（除后端默认本身就是 true 的字段）。
 */

/** 与后端 settingsvalue.ParseBool 对齐的字符串真值集合。 */
const TRUTHY_STRINGS = ['true', '1', 'yes', 'on']
/** 与后端 settingsvalue.ReadBool 对齐的字符串假值集合。 */
const FALSY_STRINGS = ['false', '0', 'no', 'off']

/**
 * resolveSettingFlag 按后端默认值归一化一个设置开关的回显值。
 *
 * @param raw      后端返回的原始字段值（可能是 undefined / null / boolean / string / number）
 * @param backendDefault 该字段在后端的出厂默认值（如 email_verification_enabled 为 false，
 *                 registration_enabled / require_admin_2fa 为 true）
 */
export function resolveSettingFlag(raw: unknown, backendDefault: boolean): boolean {
  if (raw === undefined || raw === null) return backendDefault
  if (typeof raw === 'boolean') return raw
  if (typeof raw === 'number') return Number.isFinite(raw) && raw !== 0
  if (typeof raw === 'string') {
    const normalized = raw.trim().toLowerCase()
    if (TRUTHY_STRINGS.includes(normalized)) return true
    if (FALSY_STRINGS.includes(normalized)) return false
  }
  return backendDefault
}

/** registration_config 各开关的后端出厂默认（见 normalizeRegistrationSetting）。 */
export const REGISTRATION_BACKEND_DEFAULTS: {
  registration_enabled: boolean
  invite_only_enabled: boolean
  email_verification_enabled: boolean
  email_domain_allowlist_enabled: boolean
} = {
  registration_enabled: true,
  invite_only_enabled: false,
  email_verification_enabled: false,
  email_domain_allowlist_enabled: false,
}

/** admin_security_config 的后端出厂默认（见 settingssecurity.DefaultAdminSecuritySetting）。 */
export const ADMIN_SECURITY_BACKEND_DEFAULTS: {
  require_admin_2fa: boolean
} = {
  require_admin_2fa: true,
}
