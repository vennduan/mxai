/**
 * 「忘记密码」入口的可见性判定（classic + vault 双模板共用）。
 *
 * 背景：站点配置（`/api/v1/public/config`）里带着 `email_verification_enabled`。
 * 旧写法是 `config?.email_verification_enabled !== false`，把「config 未到 / 请求失败」
 * 和「已知开启」并成一个 true。实测（item 597）：
 *   - config 慢：登录/找回路由的导航守卫会 await loadConfig()，页面在 config 到位后才挂载，
 *     所以不会闪现；
 *   - config 失败：config 停在 null，入口会一直显示，客户填完表单才撞 403。
 *
 * 因此这里把「配置是否已知」显式拆出来，入口与指引都按三态决定：
 *   未加载（pending/failed）→ 不显示入口，提示配置加载失败并可重试
 *   已加载且开启          → 显示入口
 *   已加载且关闭          → 不显示入口，提示依赖邮箱验证、联系管理员
 *
 * 关键：失败态**不能**复用「邮箱验证已关闭」的文案——那时我们并不知道开关的值，
 * 把未知说成已知会把客户和客服引向错误方向。
 */
export type AuthConfigHint = 'none' | 'verificationOff' | 'configUnavailable'

export interface AuthConfigGateInput {
  /** config 是否已成功到达（`appStore.config !== null`） */
  configLoaded: boolean
  /** config 请求是否失败（`appStore.configError`） */
  configFailed: boolean
  /** 已知的开关值；仅在 configLoaded 时有意义 */
  enabled: boolean
}

export interface AuthConfigGate {
  /** 是否渲染「忘记密码」等依赖 config 的入口 */
  showEntry: boolean
  /** 入口不显示时在位置上的说明；'none' 表示不需要说明 */
  hint: AuthConfigHint
  /** 提示配置加载失败时是否给出重试入口 */
  canRetry: boolean
}

export function resolveAuthConfigGate(input: AuthConfigGateInput): AuthConfigGate {
  // 失败优先：`loadConfig` 的 catch 只置 configError、config 仍为 null，
  // 所以 configError=true 才代表「加载失败」，不能把它并进「已知关闭」。
  if (input.configFailed) {
    return { showEntry: false, hint: 'configUnavailable', canRetry: true }
  }
  // 未加载且未失败：auth 路由的守卫会 await loadConfig()，正常到不了这里。
  // 默认拒绝入口，且不给任何说明——此刻既不知道开关值，也还没失败，
  // 说「加载失败」同样是假陈述。等结果出来再进入下面两个分支。
  if (!input.configLoaded) {
    return { showEntry: false, hint: 'none', canRetry: false }
  }
  if (!input.enabled) {
    return { showEntry: false, hint: 'verificationOff', canRetry: false }
  }
  return { showEntry: true, hint: 'none', canRetry: false }
}
