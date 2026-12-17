import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// ---------------------------------------------------------------------------
// item 693：ProductQuickBuy / buyNow 入口的「上游 auto 无限库存 -1」生产侧修复回归断言。
//
// 历史（item 687，cecd5c4d 原样钉下的修复前形态，本文件在此基础上翻转）：
// dc877d8a（item 686）在 cartAutoStockUnlimited.test.ts 里钉住购物车链路的
// 四处 -1 截 0（cart addItem/reload/patchItem、cartStock 快照刷新），但商品页
// 「立即购买」走的是另一条链：ProductQuickBuy.vue 的 handleBuyNow 不经 cart
// store，直接 buyNowStore.setItem(...)。useCheckout.ts 的 syncCartStockSnapshots
// 又在 :795 `if (isBuyNowMode.value) return` 跳过快照刷新 ⇒ buyNow item 全程
// 只有生产者写的那一份值，消费侧（691 改的 store 归一 / 刷新链）救不了它。
// 687 当时实测确认：该入口把 -1 截成 0，我方独立缺陷成立（见下方修复前注释）。
//
// 本格（item 693，玉环定案「甲」）＝修生产侧三处字段映射，使 auto 无限库存
// -1 不再在落快照时被截 0：
//   1. ProductQuickBuy.vue handleAddToCart :764
//   2. ProductQuickBuy.vue handleBuyNow :818
//   3. useProductDetail.ts buildItemPayload :422（同时喂 addToCart 与 buyNow）
// 口径与同块 upstream/manual 已在用的保 -1 版 normalizeManualStockTotal 一致，
// **不发明新归一函数**（对照：上游 f17afdd2 另立 normalizeAutoStock 并改
// publicStock.ts；本仓库为避开与门禁文件的重叠，复用文件内既有保 -1 函数）。
//
// 已知限制（不在本格修，PR 正文复述）：结账侧 useCheckout.ts:1173 / useCart.ts:158
// 的 auto 分支仍走 clamp 版 normalizeStockNumber，会把生产侧保下来的 -1 再截一次
// 0。那一处属 item 691 的消费侧文件（本格禁止改动），691 合入后 resolveAutoStockLimit
// 会把 -1 读成 null（无限）。⇒ 本文件对结账可用量的断言钉「691 合入前=0、
// 合入后应翻 null」的跨 PR 形态，见 :214 / :226 的 FLIP-after-691 注释。
//
// 形态说明：useCheckout.ts 顶层 import vue-router / vue-i18n / .vue 组件，
// ProductQuickBuy.vue 更是 .vue 文件，Node ESM 都无法直接装载（无 tests/loader.mjs，
// 本文件只 import 纯 TS 的 utils/publicStock.ts + 从源文件抠函数体求值），故沿用
// tests 目录既有的纯函数级做法（对照 quickBuyTransition.test.ts 的源码断言）：从
// 源文件**原样抠出**相关函数体求值执行 —— 断言的是随包发走的真实表达式，不是手抄镜像副本。
// ---------------------------------------------------------------------------

const read = (rel: string) => readFileSync(new URL(rel, import.meta.url), 'utf8')

// 从 `const <name> = (…) => {…}` 或 `const <name> = (…) => <表达式>` 抠出完整
// 函数源码（手写括号配对，只依赖仓库内既有代码风格：成对花括号、无字符串内
// 花括号歧义的行），再剥掉 TS 标注（本仓库这些函数只用 `: unknown` /
// `: number` / `: boolean` / `: CartItem` 这类简单标注，正则安全；抠完断言
// 无残留标注以防漂移）。
const extractFnSource = (source: string, name: string): string => {
  const sig = new RegExp(`const ${name} = \\(`)
  const match = sig.exec(source)
  assert.ok(match, `function ${name} not found in source`)
  const start = match.index

  // 配平参数列表的圆括号。
  let paramDepth = 0
  let paramEnd = -1
  for (let i = source.indexOf('(', start); i < source.length; i++) {
    if (source[i] === '(') paramDepth++
    else if (source[i] === ')') {
      paramDepth--
      if (paramDepth === 0) {
        paramEnd = i
        break
      }
    }
  }
  assert.ok(paramEnd > start, `params of ${name} not closed`)

  const afterParams = source.slice(paramEnd + 1)
  assert.match(afterParams, /^\s*=>/, `${name} must be an arrow function`)

  // `=>` 之后：花括号体走花括号配对；表达式体走到语句结束。
  const bodyOffset = paramEnd + 1 + afterParams.indexOf('>') + 1
  let cursor = bodyOffset
  while (cursor < source.length && /\s/.test(source[cursor])) cursor++
  assert.ok(cursor < source.length, `body of ${name} not found`)

  let raw = ''
  if (source[cursor] === '{') {
    let depth = 0
    for (let i = cursor; i < source.length; i++) {
      if (source[i] === '{') depth++
      else if (source[i] === '}') {
        depth--
        if (depth === 0) {
          raw = source.slice(start, i + 1)
          break
        }
      }
    }
  } else {
    // 表达式体：括号/方括号配平 + 顶格逗号或换行即止。
    let depth = 0
    for (let i = cursor; i < source.length; i++) {
      const ch = source[i]
      if ('([{'.includes(ch)) depth++
      else if (')]}'.includes(ch)) {
        if (depth === 0) {
          raw = source.slice(start, i)
          break
        }
        depth--
      } else if (ch === ',' && depth === 0) {
        raw = source.slice(start, i)
        break
      } else if ((ch === '\n' || ch === '\r') && depth === 0) {
        raw = source.slice(start, i)
        break
      }
    }
  }
  assert.ok(raw, `unbalanced braces extracting ${name}`)
  // 按"长在前"的顺序剥简单标注：`: number | null` 必须先于 `: number`。
  const stripped = raw.replace(
    /:\s*(?:number \| null|unknown|CartItem|boolean|string|number)(?=[=,){]|\s)/g,
    '',
  )
  const leftover = /\w+:\s*(?:unknown|number|boolean|string|CartItem)/.exec(stripped)
  assert.ok(!leftover, `${name}: TS annotation survived strip near "${leftover?.[0]}" — update the stripper whitelist`)
  return stripped
}

// 把抠出来的 `const x = (…) => {…}` 变成可调用的函数表达式。
const fnExpr = (source: string, name: string): string =>
  extractFnSource(source, name).replace(/^const\s+\w+\s*=\s*/, '')

const quickBuySource = read('../src/components/ProductQuickBuy.vue')
const detailSource = read('../src/composables/useProductDetail.ts')
const checkoutSource = read('../src/composables/useCheckout.ts')
const { resolveSkuAvailableStock, resolveSkuStockDisplay } = await import('../src/utils/publicStock.ts')

// 修复后生产侧应把 auto 字段路由到「保 -1 版」normalizeManualStockTotal，
// 而不是「clamp 版」normalizeStockNumber。这条正则既是修复后形态的护栏，也是
// 负向对照的抓手：源文件回退到 main（normalizeStockNumber）时本匹配即红。
const AUTO_KEEP_MAPPING = /skuAutoStockAvailable:\s*normalizeManualStockTotal\(sku\?\.auto_stock_available\)/
const AUTO_CLAMP_MAPPING = /skuAutoStockAvailable:\s*normalizeStockNumber\(sku\?\.auto_stock_available\)/

// ---------------------------------------------------------------------------
// 1) 门禁函数本身：resolveSkuAvailableStock 对 auto -1 的返回（真实 import）。
//    断言**原样保留**，仅把「与快照侧不一致即是缺陷面」措辞改成「一致性护栏」：
//    修复前门禁给 null（无限）而快照给 0（截断）⇒ 不一致；修复后生产侧保 -1、
//    门禁读 -1→null，两者一致，本函数见证该一致性。
// ---------------------------------------------------------------------------

test('resolveSkuAvailableStock 对 auto -1 返回 null（无限）——一致性护栏：门禁与修复后快照同为无限语义', () => {
  const product = { fulfillment_type: 'auto', stock_display_mode: 'exact' }
  const sku = { auto_stock_available: -1, stock_status: 'unlimited' }
  assert.equal(resolveSkuAvailableStock(product, sku), null)
  // 对照：upstream 与 manual 的 -1 同样不被这个函数截。
  assert.equal(
    resolveSkuAvailableStock({ fulfillment_type: 'upstream', stock_display_mode: 'exact' }, { upstream_stock: -1 }),
    null,
  )
  assert.equal(
    resolveSkuAvailableStock({ fulfillment_type: 'manual', stock_display_mode: 'exact' }, { manual_stock_total: -1 }),
    null,
  )
})

// ---------------------------------------------------------------------------
// 2) 组件映射：ProductQuickBuy 两处 setItem/addItem 的 auto 字段确实改走保 -1 版。
// ---------------------------------------------------------------------------

test('ProductQuickBuy handleBuyNow/handleAddToCart 的映射改用保 -1 版 normalizeManualStockTotal 写 skuAutoStockAvailable（-1 保留）', () => {
  // handleBuyNow → buyNowStore.setItem 块
  const buyNowHandler = quickBuySource.slice(quickBuySource.indexOf('const handleBuyNow'))
  const setItemBlock = buyNowHandler.slice(buyNowHandler.indexOf('buyNowStore.setItem({'))
  assert.match(setItemBlock, AUTO_KEEP_MAPPING, 'handleBuyNow must map skuAutoStockAvailable through the keep-unlimited normalizeManualStockTotal')
  assert.doesNotMatch(setItemBlock, AUTO_CLAMP_MAPPING, 'handleBuyNow must NOT route skuAutoStockAvailable through the clamping normalizeStockNumber (regression guard: red if source reverts to main)')
  // 对照：同块 manual/upstream 仍用保 -1 版（口径一致性，证明 auto 现在与它们同路）。
  assert.match(setItemBlock, /skuManualStockTotal:\s*normalizeManualStockTotal\(/)
  assert.match(setItemBlock, /skuUpstreamStock:\s*normalizeManualStockTotal\(/)

  // handleAddToCart → cartStore.addItem 块（同文件第 1 处，item 693 生产点 1）
  const addHandler = quickBuySource.slice(quickBuySource.indexOf('const handleAddToCart'))
  const addItemBlock = addHandler.slice(addHandler.indexOf('cartStore.addItem({'))
  assert.match(addItemBlock, AUTO_KEEP_MAPPING, 'handleAddToCart must map skuAutoStockAvailable through normalizeManualStockTotal')
  assert.doesNotMatch(addItemBlock, AUTO_CLAMP_MAPPING, 'handleAddToCart must NOT route skuAutoStockAvailable through normalizeStockNumber (regression guard)')

  // 行为断言：抠出组件真实的保 -1 归一函数求值，证明 auto 字段落快照时 -1 不被截。
  const keep = new Function(`return (${fnExpr(quickBuySource, 'normalizeManualStockTotal')})`)()
  assert.equal(keep(-1), -1, 'post-fix guardrail: the keep-normalizer now feeding skuAutoStockAvailable preserves -1 (unlimited sentinel)')
  assert.equal(keep(0), 0, 'control: real 0 stays 0 (a true sell-out is NOT smuggled through as unlimited)')
  assert.equal(keep(undefined), 0, 'control: missing value normalizes to 0, not -1 (no phantom unlimited)')
})

test('对照：组件 clamp 版 normalizeStockNumber 仍会把 -1 截 0——auto 字段必须避开它', () => {
  const clamp = new Function(`return (${fnExpr(quickBuySource, 'normalizeStockNumber')})`)()
  // 修复前 auto 字段错走这个函数（-1 → 0）；修复后改用 keep 版。本断言钉住
  // clamp 版的截断语义仍在（别的字段还要用），并解释为何 auto 字段必须避开它。
  assert.equal(clamp(-1), 0, 'clamp normalizeStockNumber truncates -1 to 0 — the reason the auto field was moved off it')
  assert.equal(clamp(5), 5, 'clamp is fine for non-negative counts')
})

// ---------------------------------------------------------------------------
// 3) 详情页链：useProductDetail.buildItemPayload 同时喂 addToCart 与 buyNow。
// ---------------------------------------------------------------------------

test('useProductDetail.buildItemPayload 的 auto 字段改走保 -1 版（addToCart 与 buyNow 两条链共用此载荷）', () => {
  const payloadRegion = detailSource.slice(detailSource.indexOf('const buildItemPayload'))
  assert.match(payloadRegion, AUTO_KEEP_MAPPING, 'buildItemPayload must map skuAutoStockAvailable through normalizeManualStockTotal')
  assert.doesNotMatch(payloadRegion, AUTO_CLAMP_MAPPING, 'buildItemPayload must NOT route skuAutoStockAvailable through normalizeStockNumber (regression guard)')
  // 对照：同块 manual/upstream 用保 -1 版。
  assert.match(payloadRegion, /skuManualStockTotal:\s*normalizeManualStockTotal\(/)
  assert.match(payloadRegion, /skuUpstreamStock:\s*normalizeManualStockTotal\(/)

  const keep = new Function(`return (${fnExpr(detailSource, 'normalizeManualStockTotal')})`)()
  assert.equal(keep(-1), -1, 'detail-page keep-normalizer preserves auto -1 in the payload')
})

// ---------------------------------------------------------------------------
// 4) buyNow 端到端（生产侧 + 门禁侧）：上游 auto -1 → 「立即购买」显示无限库存、
//    不误判售罄。结账可用量受 useCheckout:1173 截断（属 item 691 文件，本格不改），
//    故「结账完成」那一腿在 691 合入前仍为 0，见下一节跨 PR 形态。
// ---------------------------------------------------------------------------

// 从源文件块里抠出 skuAutoStockAvailable 实际调用的归一函数名，再取该函数真实
// 体求值 —— 端到端断言因此**依赖生产侧接线本身**：接线回退到 clamp 版，这里
// 抠到的是 normalizeStockNumber，快照立刻变 0（负向对照即红）。
const applySkuAutoMapping = (blockSource, fnSource, autoStock) => {
  const m = /skuAutoStockAvailable:\s*(\w+)\(sku\?\.auto_stock_available\)/.exec(blockSource)
  assert.ok(m, 'no skuAutoStockAvailable mapping found in block')
  const fn = new Function(`return (${fnExpr(fnSource, m[1])})`)()
  return fn(autoStock)
}

test('buyNow 端到端（生产侧+门禁）：上游 auto -1 经修复后映射落快照为 -1，门禁判定为无限（null），显示为 unlimited、不误判售罄', () => {
  // (a) 生产侧：按 handleBuyNow 源码里**真实接线的归一函数**复刻 setItem 落库结果。
  const buyNowHandler = quickBuySource.slice(quickBuySource.indexOf('const handleBuyNow'))
  const setItemBlock = buyNowHandler.slice(buyNowHandler.indexOf('buyNowStore.setItem({'))
  const snapshot = {
    productId: 1,
    skuId: 2,
    fulfillmentType: 'auto',
    skuAutoStockAvailable: applySkuAutoMapping(setItemBlock, quickBuySource, -1),
    skuStockQuantityHidden: false,
    quantity: 1,
  }
  assert.equal(snapshot.skuAutoStockAvailable, -1, 'post-fix: buyNow snapshot carries the -1 unlimited sentinel, not 0')

  // (b) 门禁侧：同一个上游 sku 过 resolveSkuAvailableStock → null（无限、可买）。
  const product = { fulfillment_type: 'auto', stock_display_mode: 'exact' }
  assert.equal(resolveSkuAvailableStock(product, { auto_stock_available: -1, stock_status: 'unlimited' }), null,
    'gate: auto -1 is unlimited, buy-now is NOT blocked as sold-out')

  // (c) 显示侧：上游 auto -1 渲染为「无限」而非「售罄」。
  const display = resolveSkuStockDisplay(product, { auto_stock_available: -1, stock_status: 'unlimited' })
  assert.equal(display.kind, 'unlimited', 'display: unlimited, not the sold-out variant')

  // (d) 真 0 对照走同一条端到端接线：接线不变，0 必须仍落 0（不被抬成无限）。
  assert.equal(applySkuAutoMapping(setItemBlock, quickBuySource, 0), 0,
    'end-to-end control: a real 0 through the same wiring stays 0')
})

test('buyNow 端到端对照（真 0 仍售罄）：auto_stock_available=0 时门禁与显示都判售罄，证明没把真售罄一起放过', () => {
  const product = { fulfillment_type: 'auto', stock_display_mode: 'exact' }
  const keep = new Function(`return (${fnExpr(quickBuySource, 'normalizeManualStockTotal')})`)()
  assert.equal(keep(0), 0, 'producer: a real 0 stays 0 (NOT promoted to unlimited)')
  assert.equal(resolveSkuAvailableStock(product, { auto_stock_available: 0, stock_status: 'out_of_stock' }), 0,
    'gate: real 0 → 0 remaining (sold out), not null')
  const display = resolveSkuStockDisplay(product, { auto_stock_available: 0, stock_status: 'out_of_stock' })
  assert.equal(display.kind, 'out', 'display: a true sell-out still shows out-of-stock')
})

// ---------------------------------------------------------------------------
// 5) 跨 PR 已知限制：结账侧第二处截断（useCheckout.ts:1173 auto 分支）。
//    本格不改 useCheckout（属 item 691），故此节钉「691 合入前=0、合入后应翻 null」，
//    措辞不再是本格 CONFIRMED BUG，而是「修复后护栏 + 691 待合」。
// ---------------------------------------------------------------------------

// 从 useCheckout.ts 抠出真实函数，按其自由变量注入依赖。
const checkoutAvailableStock = (item) => {
  const normalizeStockNumber = new Function(`return (${fnExpr(checkoutSource, 'normalizeStockNumber')})`)()
  const normalizeManualStockTotal = new Function(`return (${fnExpr(checkoutSource, 'normalizeManualStockTotal')})`)()
  const hasItemStockSnapshot = new Function(`return (${fnExpr(checkoutSource, 'hasItemStockSnapshot')})`)()
  const shouldEnforceItemStock = new Function(
    'normalizeManualStockTotal',
    'hasItemStockSnapshot',
    `return (${fnExpr(checkoutSource, 'shouldEnforceItemStock')})`,
  )(normalizeManualStockTotal, hasItemStockSnapshot)
  const itemAvailableStock = new Function(
    'normalizeStockNumber',
    'normalizeManualStockTotal',
    'shouldEnforceItemStock',
    `return (${fnExpr(checkoutSource, 'itemAvailableStock')})`,
  )(normalizeStockNumber, normalizeManualStockTotal, shouldEnforceItemStock)
  return itemAvailableStock(item)
}

test('跨 PR 形态：修复后 buyNow 快照带 -1，但结账 itemAvailableStock 在 691 合入前仍截 0', () => {
  const buyNowHandler = quickBuySource.slice(quickBuySource.indexOf('const handleBuyNow'))
  const setItemBlock = buyNowHandler.slice(buyNowHandler.indexOf('buyNowStore.setItem({'))
  const item = {
    productId: 1,
    skuId: 2,
    fulfillmentType: 'auto',
    skuAutoStockAvailable: applySkuAutoMapping(setItemBlock, quickBuySource, -1), // 生产侧修复后为 -1
    skuManualStockTotal: 0,
    skuUpstreamStock: 0,
    skuStockStatus: 'unlimited',
    skuStockQuantityHidden: false,
    skuStockEnforced: true,
    quantity: 1,
  }
  assert.equal(item.skuAutoStockAvailable, -1, 'precondition: producer fix preserves the -1 unlimited sentinel')
  const avail = checkoutAvailableStock(item)
  // 修复前（687）这里 skuAutoStockAvailable 已是 0；修复后生产侧给它 -1，
  // 但 useCheckout:1173 的 auto 分支仍 normalizeStockNumber(-1)=0 ⇒ 结账可用量
  // 在 691 落地前仍是 0（售罄）。FLIP-after-691：691 把 :1173 换成
  // resolveAutoStockLimit 后，此 avail 应为 null（无限）。
  assert.equal(avail, 0, 'known cross-PR limitation (item 691 owns useCheckout:1173): the auto branch still clamps a surviving -1 to 0 until 691 merges — FLIP to null once 691 lands')
})

test('跨 PR 形态：即便直接喂 -1，useCheckout:1173 的 auto 分支仍截 0——第二处截断点属 691', () => {
  const avail = checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: -1,
    skuStockQuantityHidden: false,
    quantity: 1,
  })
  // 钉住结账侧第二处截断（与上游 f17afdd2 修的 itemAvailableStock 同位）。
  // FLIP-after-691：691 修复后应为 null。本格不改 useCheckout，故维持 0。
  assert.equal(avail, 0, 'second truncation site lives in useCheckout.ts (item 691 file, untouched here): a raw -1 is still clamped to 0 — flips to null with 691')
})
