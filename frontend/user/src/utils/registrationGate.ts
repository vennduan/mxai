/**
 * 注册入口 / 注册表单的三态判定（classic + vault 双模板共用）。
 *
 * 背景：站点配置（`/api/v1/public/config`）里带着 `registration_enabled`。
 * 旧写法是 `config?.registration_enabled !== false`，把「config 未到 / 请求失败」
 * 和「已知开放」并成一个 true。实测（item 600）：config 接口失败时 config 停在
 * null（`stores/app.ts` 的 catch 只置 `configError`），旧判定恒为 true，
 * 注册表单照常渲染 —— 乐观说谎。
 *
 * 但也不能直接照搬 `authConfigGate`（item 597）的悲观写法：那样失败时会播
 * 「本站已关闭注册」，而我们并不知道开关的值，同样是假陈述，只是方向相反。
 *
 * 所以这里显式拆成三态（config 到达且开放是第四态）：
 *   pending （config 未到且未失败）→ 中性：不渲染表单，也不播任何开关结论
 *   failed  （config 请求失败）    → 可重试的失败提示，不谎称「已关闭注册」
 *   disabled（config 到达且关闭）  → 「本站已关闭注册」（现状行为，保留）
 *   enabled （config 到达且开启）  → 渲染注册表单
 *
 * 失败优先于「已加载」：loadConfig 的 catch 只置 configError、config 仍为 null，
 * 但即便 config 残留旧值，只要本次请求失败就该按「加载失败」处理。
 */
export type RegistrationGateState = 'pending' | 'failed' | 'disabled' | 'enabled'

export interface RegistrationGateInput {
  /** config 是否已成功到达（`appStore.config !== null`） */
  configLoaded: boolean
  /** config 请求是否失败（`appStore.configError`） */
  configFailed: boolean
  /** 已知的开关值；仅在 configLoaded 时有意义 */
  registrationEnabled: boolean
}

export interface RegistrationGate {
  /** 三态（外加 enabled）的机器可读状态 */
  state: RegistrationGateState
  /** 是否渲染注册表单 */
  showForm: boolean
  /** 是否显示「本站已关闭注册」 */
  showDisabledNotice: boolean
  /** 是否显示「站点信息加载失败」的可重试提示 */
  showLoadFailure: boolean
  /** 失败提示是否给出重试入口 */
  canRetry: boolean
}

export function resolveRegistrationGate(input: RegistrationGateInput): RegistrationGate {
  if (input.configFailed) {
    return {
      state: 'failed',
      showForm: false,
      showDisabledNotice: false,
      showLoadFailure: true,
      canRetry: true,
    }
  }
  // 未加载且未失败：auth 路由的守卫会 await loadConfig()，正常到不了这里。
  // 此刻既不知道开关值，也还没失败——说「已关闭」或「加载失败」都是假陈述，
  // 所以保持中性：什么都不渲染，也不给结论。
  if (!input.configLoaded) {
    return {
      state: 'pending',
      showForm: false,
      showDisabledNotice: false,
      showLoadFailure: false,
      canRetry: false,
    }
  }
  if (!input.registrationEnabled) {
    return {
      state: 'disabled',
      showForm: false,
      showDisabledNotice: true,
      showLoadFailure: false,
      canRetry: false,
    }
  }
  return {
    state: 'enabled',
    showForm: true,
    showDisabledNotice: false,
    showLoadFailure: false,
    canRetry: false,
  }
}
