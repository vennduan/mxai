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
// 0。那一处属 item 691 的消费侧文件（本格禁止改动）⇒ **buyNow 结账腿在 691 合入前
// 仍显示售罄**，693 先合缩短不了这个窗口。原 687 文件在 :214/:226 钉过该结账形态，
// 玉环裁定 C（item 693）将其删除：把待修缺陷写成断言、指望另一个 PR 来翻是一笔债；
// 这两条改由 691 第二段以**修复后形态**（结账可用量 = null 无限）在本文件新增。
//
// 形态说明（硬要求，691 二段及后续加断言者照做）：useCheckout.ts 顶层 import
// vue-router / vue-i18n / .vue 组件，ProductQuickBuy.vue 更是 .vue 文件，Node ESM
// 都无法直接装载 —— 故**本文件只用「从源文件抠函数体 new Function 求值」这套机制，
// 不装载 .vue、不使用 tests/loader.mjs**，只 import 纯 TS 的 utils/publicStock.ts。
// 沿用 tests 目录既有做法（对照 quickBuyTransition.test.ts 的源码断言）：从源文件
// **原样抠出**相关函数体求值执行 —— 断言的是随包发走的真实表达式，不是手抄镜像副本。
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
  // 允许参数与 `=>` 之间有返回值标注（如 `): number | null =>`，checkout 侧
  // resolveAutoStockLimit 即为此形态）；标注内不含 `=`/`>`，正则安全。
  const arrowMatch = /^\s*(?::\s*[^=>]+?)?\s*=>/.exec(afterParams)
  assert.ok(arrowMatch, `${name} must be an arrow function`)

  // `=>` 之后：花括号体走花括号配对；表达式体走到语句结束。
  const bodyOffset = paramEnd + 1 + arrowMatch[0].length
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
//    不误判售罄。结账可用量那一腿仍被 useCheckout:1173 截断（属 item 691 文件，
//    本格不改，见文件头已知限制）——按裁定 C 不在本格钉跨 PR pin，691 二段将以
//    修复后形态在本文件补「结账可用量 = null」断言（沿用本文件的抠取机制）。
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
// 5) 语义钉（玉环复核 #71 追加，只新增不删）：normalizeManualStockTotal 的
//    「仅 -1 是无限」负数语义。抠取对象 = **ProductQuickBuy.vue:537-543 定义的
//    normalizeManualStockTotal**（非有限→0 / floor / `i===-1`→-1 / 其余
//    Math.max(i,0)），按函数名直接抠，与三处调用点的接线无关——#71 改的只是
//    调用点，此函数 main 上本就有，故源文件回退的负向对照里**这条应当仍绿**
//    （守的是「函数语义不被顺手改」，不是本次接线）。它自己的真对照是
//    **变异对照**：去掉 `i===-1` 分支后本钉必须红。
//    本钉**刻意不引用 691 侧任何归一函数**（useCart.ts / cartStock.ts /
//    cart.ts / useCheckout.ts 均不出现于此）——691 第二段为它自己那份副本另立
//    同形钉，两份各自钉各自的，不制造跨 PR 依赖。
//    这是刻意的语义决定：**只有 -1 是「无限」约定，其余负数一律按 0**（与
//    upstream/manual 同形）。钉住它是为了防止后人以为「负数就该是无限」而顺手
//    把 -2 之类放行成无限——那会把脏数据伪装成不限库存。
// ---------------------------------------------------------------------------

test('语义钉：ProductQuickBuy.vue:537-543 的 normalizeManualStockTotal 只有 -1 是无限，其余负数按 0（-2→0 / 0.7→0 / undefined与NaN→0）', () => {
  // 按函数名抠源文件里的那份定义（沿用文件头的抠函数体机制，不开第二套跑法）。
  const keep = new Function(`return (${fnExpr(quickBuySource, 'normalizeManualStockTotal')})`)()
  assert.equal(keep(-1), -1, 'only -1 is the unlimited sentinel — must survive as -1')
  assert.equal(keep(-2), 0, 'deliberate semantics: other negatives are NOT unlimited — -2 clamps to 0')
  assert.equal(keep(0.7), 0, 'fractional counts floor to 0 (never rounded up, never treated as unlimited)')
  assert.equal(keep(undefined), 0, 'missing value normalizes to 0, not -1 (no phantom unlimited)')
  assert.equal(keep(NaN), 0, 'NaN normalizes to 0, not -1')
})



// ---------------------------------------------------------------------------
// 6) item 691 第二段第 2 半（玉环裁定 C）：结账侧修复后形态的接线断言 +
//    useCart.ts 副本的语义钉。
//    背景：#71 修了 buyNow 生产侧（快照保 -1），但结账侧两处消费点
//    （useCheckout.ts itemAvailableStock 的 auto 分支、useCart.ts 同位分支）
//    仍走 clamp 版 normalizeStockNumber，会把保下来的 -1 再截一次 0——即原
//    687 文件（cecd5c4d）:214/:226 钉过的「两处都要修」。#72（item 691 第一段）
//    把这两处改走共享 resolveAutoStockLimit（-1 → null 无限、真 0 → 0 售罄）。
//    本节按**修复后形态**重新钉这两处（对应原 :214/:226），并给 useCart.ts
//    自己的 normalizeManualStockTotal 副本钉一条独立语义钉——与第 5 节钉的
//    ProductQuickBuy.vue 副本各钉各的，不互相引用、不造跨 PR 依赖。
//    装载方式沿用文件头硬要求：只用抠函数体 new Function 求值，不装载 .vue、
//    不使用 tests/loader.mjs、不开第二套跑法。
// ---------------------------------------------------------------------------

const checkoutSource = read('../src/composables/useCheckout.ts')
const cartComposableSource = read('../src/composables/useCart.ts')
// resolveAutoStockLimit 定义在 utils/cartStock.ts（useCheckout 只是 import 它），
// 仍按文件头硬要求以文本抠函数体、不 import、不引 loader.mjs。
const cartStockSource = read('../src/utils/cartStock.ts')

// 从两份源码里找定义了 <name> 的那份抠出函数体求值。resolveAutoStockLimit 的
// 宿主是 cartStock.ts，且它体内引用 normalizeAutoStock（同文件），需一并抠出注入；
// 结账侧回退到 main 时 auto 分支改调 useCheckout 本文件内的 clamp 版
// normalizeStockNumber，宿主换成 checkoutSource、无外部依赖。两种形态都覆盖。
const evalNormalizer = (name) => {
  const host = checkoutSource.includes(`const ${name} = (`) ? checkoutSource : cartStockSource
  if (name === 'resolveAutoStockLimit') {
    const normalizeAutoStock = new Function(`return (${fnExpr(cartStockSource, 'normalizeAutoStock')})`)()
    return new Function('normalizeAutoStock', `return (${fnExpr(host, name)})`)(normalizeAutoStock)
  }
  return new Function(`return (${fnExpr(host, name)})`)()
}

// 抠出 useCheckout 的结账可用量链并按**真实接线**注入依赖：先从源码里读出
// auto 分支实际调用的归一函数名（修复后 = 共享 resolveAutoStockLimit；回退到
// main = 文件内 clamp 版 normalizeStockNumber），再从同一份源码抠出该函数的
// 真实体注入 itemAvailableStock —— 与第 4 节 applySkuAutoMapping 同法，断言
// 因此直接吃接线本身：结账侧回退，这里求值的就是 clamp 语义，-1 → 0，
// 修复后断言立即红（负向对照的抓手）。
const checkoutAvailableStock = (item) => {
  const autoBranch = /if \(item\.fulfillmentType === 'auto'\) \{\s*return (\w+)\(item\.skuAutoStockAvailable\)/.exec(checkoutSource)
  assert.ok(autoBranch, 'auto branch of useCheckout.itemAvailableStock not found — update this anchor regex if the source shape changed')
  const autoNormalizer = evalNormalizer(autoBranch[1])
  const normalizeManualStockTotal = new Function(`return (${fnExpr(checkoutSource, 'normalizeManualStockTotal')})`)()
  const hasItemStockSnapshot = new Function(`return (${fnExpr(checkoutSource, 'hasItemStockSnapshot')})`)()
  const shouldEnforceItemStock = new Function(
    'normalizeManualStockTotal',
    'hasItemStockSnapshot',
    `return (${fnExpr(checkoutSource, 'shouldEnforceItemStock')})`,
  )(normalizeManualStockTotal, hasItemStockSnapshot)
  const itemAvailableStock = new Function(
    autoBranch[1],
    'normalizeManualStockTotal',
    'shouldEnforceItemStock',
    'hasItemStockSnapshot',
    `return (${fnExpr(checkoutSource, 'itemAvailableStock')})`,
  )(autoNormalizer, normalizeManualStockTotal, shouldEnforceItemStock, hasItemStockSnapshot)
  return itemAvailableStock(item)
}

test('结账侧接线断言（原 :214 的修复后形态）：ProductQuickBuy buyNow 快照带 -1 进 useCheckout.itemAvailableStock，auto 分支返回 null（无限）而不是 0', () => {
  // 快照按第 4 节同一抓手从生产侧真实接线复刻（#71 已在 main：保 -1）。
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
  assert.equal(snapshot.skuAutoStockAvailable, -1, 'precondition: post-#71 buyNow snapshot carries the -1 unlimited sentinel')
  // #72 修复后结账侧：-1 → null（无限、可过结账），不再被截成 0 误报售罄。
  assert.equal(checkoutAvailableStock(snapshot), null,
    'post-fix: checkout itemAvailableStock resolves the -1 snapshot to null (unlimited), not 0 (sold-out)')
  // 真 0 对照走同一条链：库存真是 0 时必须仍是 0（售罄），证明 null 不是无脑放行。
  assert.equal(checkoutAvailableStock({ ...snapshot, skuAutoStockAvailable: 0 }), 0,
    'control: a real 0 through the same checkout chain is still 0 (sold out), not unlimited')
})

test('结账侧接线断言（原 :226 的修复后形态）：绕过快照直接喂 -1 进结账侧也返回 null——证明第二处截断点（#72 改的 auto 分支本身）已修', () => {
  // 不经 ProductQuickBuy / store 快照，直接构造 item ——钉的是 itemAvailableStock
  // auto 分支自身（原 687 注释「两处都要修」的第二处），与上一条互补。
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: -1,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), null, 'post-fix: the auto branch itself maps -1 to null (unlimited) — the second truncation site is closed')
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: 0,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), 0, 'control: real 0 fed directly is still 0 (sold out)')
})

// ---------------------------------------------------------------------------
// 7) item 1033（E2E 实测缺陷）：登录用户购物车由服务端摘要水合（mapServerCartItem
//    不带 per-SKU 库存），结算页 refreshCartStockSnapshots 才补齐库存 + 快照时间戳。
//    在快照到位之前——尤其刷新失败（网络抖动/商品详情 5xx）时——auto / upstream 的
//    库存字段是 undefined。修复前 itemAvailableStock 的 auto / upstream 分支把
//    undefined 经 `?? 0` / resolveAutoStockLimit(undefined) 当成 0 ⇒ 误判「已售罄」，
//    提交按钮永久禁用，顾客明明有货却下不了单（manual 分支早已被 shouldEnforceItemStock
//    的 hasItemStockSnapshot 门挡住，这两支漏了同一道门）。
//    修复：无快照且库存字段为 null/undefined 时返回 null（未知＝不阻断），真实库存由
//    服务端下单校验兜底。下面两条钉修复形态，一条钉「有快照仍未知按 0」的保守对照。
// ---------------------------------------------------------------------------

test('结账侧 item 1033：auto 项无快照且库存 undefined → null（不误判售罄），有快照时 undefined 仍按 0', () => {
  // 无 skuStockSnapshotAt（= 服务端水合、刷新未成功）+ auto 库存未知 ⇒ 放行。
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: undefined,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), null, 'post-fix: auto item without a snapshot and unknown stock is NOT sold-out (checkout not blocked)')
  // 对照：真 0 且无快照也放行不了——0 是「已知售罄」，不是「未知」。
  // （0 != null，新门不触发，落到 resolveAutoStockLimit(0) = 0。）
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: 0,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), 0, 'control: a known 0 (not null) is still sold out even without a snapshot')
  // 有快照但字段仍 undefined（异常态）：保守按 0，证明 null 放行只针对「无快照」窗口。
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: undefined,
    skuStockSnapshotAt: new Date().toISOString(),
    skuStockQuantityHidden: false,
    quantity: 1,
  }), 0, 'control: with a snapshot present, undefined stock is treated as 0 (the bypass is snapshot-window only)')
})

test('结账侧 item 1033：upstream 项无快照且库存 undefined → null（不误判售罄）', () => {
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'upstream',
    skuUpstreamStock: undefined,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), null, 'post-fix: upstream item without a snapshot and unknown stock is NOT sold-out')
  assert.equal(checkoutAvailableStock({
    fulfillmentType: 'upstream',
    skuUpstreamStock: 0,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), 0, 'control: known 0 upstream without snapshot is still sold out')
})

// useCart.ts 的 itemAvailableStock 是同形缺陷的第二处（购物车页数量警告/上限）。
// 该文件不 import vue-router，但顶层仍 import .vue / i18n，Node 装载不了，沿用抠函数体法。
const cartAvailableStock = (item) => {
  const autoBranch = /if \(item\.fulfillmentType === 'auto'\) \{\s*return (\w+)\(item\.skuAutoStockAvailable\)/.exec(cartComposableSource)
  assert.ok(autoBranch, 'auto branch of useCart.itemAvailableStock not found — update this anchor regex if the source shape changed')
  const autoNormalizer = cartComposableSource.includes(`const ${autoBranch[1]} = (`)
    ? new Function(`return (${fnExpr(cartComposableSource, autoBranch[1])})`)()
    : new Function(
      'normalizeAutoStock',
      `return (${fnExpr(cartStockSource, autoBranch[1])})`,
    )(new Function(`return (${fnExpr(cartStockSource, 'normalizeAutoStock')})`)())
  const normalizeManualStockTotal = new Function(`return (${fnExpr(cartComposableSource, 'normalizeManualStockTotal')})`)()
  const hasItemStockSnapshot = new Function(`return (${fnExpr(cartComposableSource, 'hasItemStockSnapshot')})`)()
  const shouldEnforceItemStock = new Function(
    'normalizeManualStockTotal',
    'hasItemStockSnapshot',
    `return (${fnExpr(cartComposableSource, 'shouldEnforceItemStock')})`,
  )(normalizeManualStockTotal, hasItemStockSnapshot)
  const itemAvailableStock = new Function(
    autoBranch[1],
    'normalizeManualStockTotal',
    'shouldEnforceItemStock',
    'hasItemStockSnapshot',
    `return (${fnExpr(cartComposableSource, 'itemAvailableStock')})`,
  )(autoNormalizer, normalizeManualStockTotal, shouldEnforceItemStock, hasItemStockSnapshot)
  return itemAvailableStock(item)
}

test('购物车侧 item 1033：useCart.itemAvailableStock 对 auto/upstream 无快照 + undefined 库存同样返回 null', () => {
  assert.equal(cartAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: undefined,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), null, 'useCart: auto unknown-without-snapshot is NOT sold-out (quantity hint not forced to 售罄)')
  assert.equal(cartAvailableStock({
    fulfillmentType: 'upstream',
    skuUpstreamStock: undefined,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), null, 'useCart: upstream unknown-without-snapshot is NOT sold-out')
  assert.equal(cartAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: 0,
    skuStockQuantityHidden: false,
    quantity: 1,
  }), 0, 'useCart control: known 0 auto still sold out')
})

// 语义钉（对应第 5 节对组件副本的同形钉，本条钉 useCart.ts 那份副本）。
// 抠取对象 = useCart.ts 定义的 normalizeManualStockTotal（#72 删的是 useCart 的
// normalizeStockNumber 与 auto 分支接线，**没碰这份副本**，main 上 :124 本就有）。
// 因此结账侧回退的负向对照里本条**应当仍绿**（守「函数语义不被顺手改」）；
// 它自己的红法是变异对照：去掉 `integerValue === -1` 分支后本钉必须红。
// 刻意不引用组件第 5 节那份断言——两份副本各钉各的，互不依赖。
test('语义钉：useCart.ts 的 normalizeManualStockTotal 副本只有 -1 是无限，其余负数按 0（-2→0 / 0.7→0 / undefined与NaN→0）', () => {
  const keep = new Function(`return (${fnExpr(cartComposableSource, 'normalizeManualStockTotal')})`)()
  assert.equal(keep(-1), -1, 'only -1 is the unlimited sentinel — must survive as -1')
  assert.equal(keep(-2), 0, 'deliberate semantics: other negatives are NOT unlimited — -2 clamps to 0')
  assert.equal(keep(0.7), 0, 'fractional counts floor to 0 (never rounded up, never treated as unlimited)')
  assert.equal(keep(undefined), 0, 'missing value normalizes to 0, not -1 (no phantom unlimited)')
  assert.equal(keep(NaN), 0, 'NaN normalizes to 0, not -1')
})
