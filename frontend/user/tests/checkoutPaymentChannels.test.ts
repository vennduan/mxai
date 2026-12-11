import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'
import {
  reconcileSelectedChannel,
  resolveCheckoutChannelFlags,
  resolveCheckoutChannelView,
} from '../src/utils/checkoutPaymentChannels.ts'

const here = dirname(fileURLToPath(import.meta.url))
const src = (relative: string) => readFileSync(resolve(here, '..', relative), 'utf8')

const AUTH_BASE = {
  requiresOnlineChannel: true,
  isAuthenticated: true,
  configLoaded: true,
  configFailed: false,
  previewFailed: false,
  orderLoaded: false,
  orderFailed: false,
}

test('结算渠道：登录态请求 pending 时是 loading，绝不落到空态', () => {
  const pending = resolveCheckoutChannelFlags({ ...AUTH_BASE, channelCount: 0 })
  assert.equal(pending.loading, true)
  assert.equal(pending.view, 'loading')
  assert.notEqual(pending.view, 'empty', 'pending must never render "no payment channels"')
})

test('结算渠道：登录态可用配置渠道回退时直接渲染渠道，不出 loading', () => {
  const fallback = resolveCheckoutChannelFlags({ ...AUTH_BASE, channelCount: 2 })
  assert.equal(fallback.view, 'channels')
  assert.equal(fallback.loading, false)
})

test('结算渠道：登录态请求失败是 load-failed（可重试），不是空态', () => {
  const failed = resolveCheckoutChannelFlags({ ...AUTH_BASE, orderFailed: true, channelCount: 0 })
  assert.equal(failed.view, 'load-failed')
  assert.equal(failed.loadFailed, true)
})

test('结算渠道：只有成功 resolve 空数组才进入空态', () => {
  const empty = resolveCheckoutChannelFlags({ ...AUTH_BASE, orderLoaded: true, channelCount: 0 })
  assert.deepEqual(empty, { loading: false, loadFailed: false, view: 'empty' })
})

test('结算渠道：preview 失败时渠道请求压根不会发起，进入 load-failed 而不是永久 loading', () => {
  const flags = resolveCheckoutChannelFlags({ ...AUTH_BASE, previewFailed: true, channelCount: 0 })
  assert.equal(flags.view, 'load-failed')
})

test('结算渠道：访客配置加载中 / 加载失败 / 成功三态', () => {
  const guestBase = {
    requiresOnlineChannel: true,
    isAuthenticated: false,
    configLoaded: false,
    configFailed: false,
    previewFailed: false,
    orderLoaded: false,
    orderFailed: false,
    channelCount: 0,
  }
  assert.equal(resolveCheckoutChannelFlags(guestBase).view, 'loading')
  assert.equal(resolveCheckoutChannelFlags({ ...guestBase, configFailed: true }).view, 'load-failed')
  assert.equal(resolveCheckoutChannelFlags({ ...guestBase, configLoaded: true, channelCount: 3 }).view, 'channels')
  assert.equal(resolveCheckoutChannelFlags({ ...guestBase, configLoaded: true, channelCount: 0 }).view, 'empty')
})

test('结算渠道：钱包抵扣后不需要线上渠道时不出三态', () => {
  const flags = resolveCheckoutChannelFlags({ ...AUTH_BASE, requiresOnlineChannel: false })
  assert.equal(flags.view, 'empty')
  assert.equal(flags.loading, false)
  assert.equal(flags.loadFailed, false)
})

test('结算渠道：视图分支顺序固定为 loading → load-failed → channels → empty', () => {
  // loading 优先于失败的旧状态（请求重发中）
  assert.equal(resolveCheckoutChannelView({ loading: true, loadFailed: true, channelCount: 0 }), 'loading')
  assert.equal(resolveCheckoutChannelView({ loading: false, loadFailed: true, channelCount: 5 }), 'load-failed')
  assert.equal(resolveCheckoutChannelView({ loading: false, loadFailed: false, channelCount: 5 }), 'channels')
  assert.equal(resolveCheckoutChannelView({ loading: false, loadFailed: false, channelCount: 0 }), 'empty')
})

test('结算渠道：异步结果裁掉已选渠道时清空选择并标记', () => {
  const kept = reconcileSelectedChannel({ selectedChannelId: 2, channels: [{ id: 2 }, { id: 3 }] })
  assert.deepEqual(kept, { selectedChannelId: 2, selectionCleared: false })

  const dropped = reconcileSelectedChannel({ selectedChannelId: 1, channels: [{ id: 2 }] })
  assert.deepEqual(dropped, { selectedChannelId: null, selectionCleared: true })

  const disabled = reconcileSelectedChannel({
    selectedChannelId: 1,
    channels: [{ id: 1 }],
    isDisabled: () => true,
  })
  assert.deepEqual(disabled, { selectedChannelId: null, selectionCleared: true })

  const untouched = reconcileSelectedChannel({ selectedChannelId: null, channels: [] })
  assert.deepEqual(untouched, { selectedChannelId: null, selectionCleared: false })
})

test('结算渠道：两个模板的三态分支先于渠道列表和空态分支', () => {
  const directive = /v-(else-)?if="([^"]*)"/gi

  for (const file of ['src/views/Checkout.vue', 'src/templates/vault/Checkout.vue']) {
    const source = src(file)
    const matches = [...source.matchAll(directive)]
      .map((match) => ({ kind: match[1] ? 'else-if' : 'if', expr: match[2] }))
      .filter((item) => item.expr.includes('requiresOnlineChannel'))

    const loadingIndex = matches.findIndex((item) => item.expr.includes("paymentChannelsView === 'loading'"))
    const failedIndex = matches.findIndex((item) => item.expr.includes("paymentChannelsView === 'load-failed'"))
    const dataIndex = matches.findIndex((item) => item.expr.includes('paymentChannels.length > 0'))
    // 空态紧跟在数据分支之后（后面还有“选择被清空”的提示条，它不属于这条链）
    const emptyIndex = dataIndex + 1
    const emptyBranch = matches[emptyIndex]

    for (const [name, index] of Object.entries({ loadingIndex, failedIndex, dataIndex })) {
      assert.notEqual(index, -1, `${file}: ${name} branch missing`)
    }
    assert.ok(loadingIndex < failedIndex, `${file}: loading must come before load-failed`)
    assert.ok(failedIndex < dataIndex, `${file}: load-failed must come before data`)
    assert.ok(emptyIndex > dataIndex, `${file}: empty branch must be the last link of the chain`)
    assert.equal(emptyBranch.kind, 'else-if', `${file}: empty branch must be an else-if`)
    assert.ok(
      !emptyBranch.expr.includes('length === 0'),
      `${file}: empty branch must rely on branch order, not on length === 0`,
    )
    // 定位这条 else-if 的标签体：防止空态分支被换成别的提示
    const branchMarker = `v-else-if="${emptyBranch.expr}"`
    const branchStart = source.indexOf(branchMarker)
    assert.ok(branchStart !== -1, `${file}: empty branch marker not found`)
    const branchBody = source.slice(branchStart, source.indexOf('</div>', branchStart))
    assert.ok(branchBody.includes('noPaymentChannels'), `${file}: empty branch must render noPaymentChannels`)
  }
})

test('结算渠道：重试按钮真的重发请求，加载态由请求状态驱动', () => {
  const source = src('src/composables/useCheckout.ts')
  const retryIndex = source.indexOf('const retryPaymentChannels')
  assert.notEqual(retryIndex, -1, 'retryPaymentChannels missing')
  const retryBody = source.slice(retryIndex, source.indexOf('\n  const ', retryIndex + 10))
  assert.ok(/loadOrderPaymentChannels\(\)/.test(retryBody), 'authenticated retry must re-issue channel request')
  assert.ok(/loadConfig\(true\)/.test(retryBody), 'guest retry must reload site config')

  // 请求开始即置「未就绪」，成功/失败分别落到 loaded / failed
  const loadIndex = source.indexOf('const loadOrderPaymentChannels')
  const loadBody = source.slice(loadIndex, source.indexOf('const retryPaymentChannels', loadIndex))
  assert.ok(/orderPaymentChannelsLoaded\.value = true/.test(loadBody), 'success must mark loaded')
  assert.ok(/orderPaymentChannelsFailed\.value = true/.test(loadBody), 'failure must mark failed')
})