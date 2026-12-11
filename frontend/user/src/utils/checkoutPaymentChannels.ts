/**
 * 结算页支付渠道的视图状态与选中项收敛。
 *
 * 抽成纯函数是为了能被单元测试直接驱动。之前的 bug 是 `paymentChannels` 这个
 * computed 无法区分「渠道还没到」和「渠道真的是空」：登录态下渠道要等
 * 价格预览 + 250ms 防抖 + 单独的渠道请求，这段时间列表一直是 `[]`，
 * 模板直接命中空态分支，于是先闪一下「暂无可用的支付方式」。
 *
 * 约定（两个结算模板必须按此顺序分支，顺序错了会被
 * checkoutPaymentChannels 分支顺序测试抓住）：
 *   loading → load-failed → channels → empty
 *
 * 顺序之外还有一条：loading 只在「没有任何可展示渠道」时成立。
 * 登录态未登录拿到的站点配置渠道可以先顶上，避免先空后有。
 */
export type CheckoutChannelView = 'loading' | 'load-failed' | 'channels' | 'empty'

export interface CheckoutChannelFlagsInput {
  /** 当前金额是否还需要线上支付渠道（钱包全额抵扣时整块不展示） */
  requiresOnlineChannel: boolean
  isAuthenticated: boolean
  /** 站点配置是否已到（访客渠道完全依赖它） */
  configLoaded: boolean
  /** 站点配置是否失败 */
  configFailed: boolean
  /** 评分/商品异常导致的价格预览失败（登录态渠道请求依赖 preview，不会发起） */
  previewFailed: boolean
  /** 登录态单独渠道请求是否已就绪 */
  orderLoaded: boolean
  /** 登录态单独渠道请求是否失败 */
  orderFailed: boolean
  /** 当前可展示渠道数（含回退来源，已过滤） */
  channelCount: number
}

export interface CheckoutChannelFlags {
  loading: boolean
  loadFailed: boolean
  view: CheckoutChannelView
}

/**
 * 把「谁在拉渠道」「拉到了没有」收敛成模板用的三个状态量。
 *
 * 登录态：渠道来自 `orderPaymentChannels`（preview 之后单独请求）。就绪前配置渠道可顶上，
 * 但只有「连回退渠道都没有」才算 loading —— 有回退渠道就直接渲染，不再闪空。
 * 访客：渠道就是站点配置本身，配置还没到且没有失败时算 loading。
 */
export function resolveCheckoutChannelFlags(input: CheckoutChannelFlagsInput): CheckoutChannelFlags {
  let loading = false
  let loadFailed = false

  if (input.requiresOnlineChannel) {
    if (!input.isAuthenticated) {
      if (!input.configLoaded) {
        loadFailed = input.configFailed
        loading = !input.configFailed
      }
    } else if (!input.orderLoaded) {
      // preview 失败时渠道请求根本没发起，留在 loading 会永远转圈
      if (input.previewFailed) {
        loadFailed = true
      } else {
        loadFailed = input.orderFailed
        loading = !input.orderFailed
      }
    }
  }

  const view = resolveCheckoutChannelView({
    loading,
    loadFailed,
    channelCount: input.channelCount,
  })

  return {
    // 已能展示渠道时不再对外报「加载中」，模板只看 view，但标记也不该自相矛盾
    loading: view === 'loading',
    loadFailed: view === 'load-failed',
    view,
  }
}

export interface CheckoutChannelViewInput {
  loading: boolean
  loadFailed: boolean
  channelCount: number
}

export function resolveCheckoutChannelView(input: CheckoutChannelViewInput): CheckoutChannelView {
  // 已有可展示的回退渠道时不再是「加载中」：先渲染渠道，异步结果到了再替换。
  if (input.loading && input.channelCount === 0) return 'loading'
  if (input.loadFailed) return 'load-failed'
  if (input.channelCount > 0) return 'channels'
  return 'empty'
}

/**
 * 渠道列表变化后收敛选中项。
 *
 * 异步渠道结果为准：若先前在回退列表里选中的渠道被异步结果裁掉，
 * 必须清空选择并告知用户（不静默丢弃）。
 */
export function reconcileSelectedChannel(input: {
  selectedChannelId: number | null
  channels: any[]
  isDisabled?: (channel: any) => boolean
}): { selectedChannelId: number | null; selectionCleared: boolean } {
  const current = input.selectedChannelId
  if (!current) return { selectedChannelId: current, selectionCleared: false }
  const found = input.channels.find((channel) => Number(channel?.id) === Number(current))
  if (!found || input.isDisabled?.(found)) {
    return { selectedChannelId: null, selectionCleared: true }
  }
  return { selectedChannelId: current, selectionCleared: false }
}