import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// ---------------------------------------------------------------------------
// item 687：ProductQuickBuy / buyNow 入口的「auto 无限库存 -1」回归断言。
//
// 背景：dc877d8a（item 686）在 cartAutoStockUnlimited.test.ts 里钉住购物车
// 链路的四处 -1 截 0（cart addItem/reload/patchItem、cartStock 快照刷新），
// 但商品页「立即购买」走的是另一条链：ProductQuickBuy.vue 的 handleBuyNow
// 不经 cart store，直接 buyNowStore.setItem(...)。本文件补钉这条入口。
//
// 判定结果（写测试时实测）：**该入口同样把 -1 截成 0，我方独立缺陷成立**。
//   - 组件 :810 起 setItem 的字段映射里
//     `skuAutoStockAvailable: normalizeStockNumber(sku?.auto_stock_available)`
//     用的是组件内联的 clamp 版 normalizeStockNumber（:531，
//     Math.max(floor(v), 0)），-1 → 0；同块的 skuManualStockTotal /
//     skuUpstreamStock 用的是保 -1 版 normalizeManualStockTotal（:537），
//     对照可见 auto 字段就是漏配。
//   - buyNow store（stores/buyNow.ts）是纯浅拷贝（item = {...newItem}），
//     不做任何归一 —— 截断全部发生在组件侧，store 本身无罪。
//   - 结账侧 useCheckout.ts 的 itemAvailableStock 从这条快照重新推导：
//     auto 分支 normalizeStockNumber(item.skuAutoStockAvailable)（:1173），
//     拿到的是已被截成 0 的值 → 返回 0 → 上限/售罄判定把商品判成不可买。
//     注意即便快照侥幸带 -1，:1173 这个 auto 分支自己也会再截一次
//     （auto 与 upstream/manual 不同，没有 -1 直通），两处任修其一都不够。
//   - 而门禁用的是 utils/publicStock.ts 的 resolveSkuAvailableStock：
//     auto & auto_stock_available<0 → **null（无限）**，不截。所以门禁
//     （available===null → 可买、limit 不受库存约束）与落库快照
//     在修复前就已经不一致：买家能点「立即购买」，结账却被 0 卡死。
//
// 本文件只新增测试，不改生产代码。断言钉住当前（修复前）行为；前端修复
// 落地时把标 `CONFIRMED BUG` / `FLIP` 的期望按注释翻转（并删「确认缺陷」
// 措辞），本入口归入玉环已立的前端修复格，不在 item 687 的 UTC 修复 PR 里修。
//
// 形态说明：useCheckout.ts 顶层 import vue-router / vue-i18n / .vue 组件，
// ProductQuickBuy.vue 更是 .vue 文件，Node ESM 都无法直接装载（tests/loader.mjs
// 只补解析能力，不解 .vue），故沿用 tests 目录既有的纯函数级做法（对照
// quickBuyTransition.test.ts 的源码断言）：从源文件**原样抠出**相关函数体
// 求值执行 —— 断言的是随包发走的真实表达式，不是手抄镜像副本。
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
const checkoutSource = read('../src/composables/useCheckout.ts')
const { resolveSkuAvailableStock } = await import('../src/utils/publicStock.ts')

// ---------------------------------------------------------------------------
// 1) 门禁函数本身：resolveSkuAvailableStock 对 auto -1 的返回（真实 import）。
// ---------------------------------------------------------------------------

test('resolveSkuAvailableStock 对 auto -1 返回 null（无限），门禁侧不截——与快照侧的不一致即是缺陷面', () => {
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
// 2) 组件映射：handleBuyNow 里 setItem 的 auto 字段确实走 clamp 版归一。
// ---------------------------------------------------------------------------

test('handleBuyNow 的 setItem 映射用 clamp 版 normalizeStockNumber 写 skuAutoStockAvailable（-1 → 0）', () => {
  // (a) 结构性断言：该表达式必须在 handleBuyNow 的 buyNowStore.setItem 块内。
  const handler = quickBuySource.slice(quickBuySource.indexOf('const handleBuyNow'))
  const setItemBlock = handler.slice(handler.indexOf('buyNowStore.setItem({'))
  assert.match(
    setItemBlock,
    /skuAutoStockAvailable:\s*normalizeStockNumber\(sku\?\.auto_stock_available\)/,
    'handleBuyNow setItem must map skuAutoStockAvailable through normalizeStockNumber (pin: this is the truncating choice)',
  )
  // 对照：同块 manual/upstream 用的是保 -1 版。
  assert.match(setItemBlock, /skuManualStockTotal:\s*normalizeManualStockTotal\(/)
  assert.match(setItemBlock, /skuUpstreamStock:\s*normalizeManualStockTotal\(/)

  // (b) 行为断言：抠出组件真实的两把归一函数求值。
  const clamp = new Function(`return (${fnExpr(quickBuySource, 'normalizeStockNumber')})`)()
  const keep = new Function(`return (${fnExpr(quickBuySource, 'normalizeManualStockTotal')})`)()
  assert.equal(clamp(-1), 0, 'CONFIRMED BUG: component-local normalizeStockNumber clamps auto -1 to 0 — FLIP: assert -1 once the fix routes this field through the keep-unlimited normalizer')
  assert.equal(keep(-1), -1, 'control: normalizeManualStockTotal preserves -1')
})

// ---------------------------------------------------------------------------
// 3) 结账侧：buyNow.setItem 的产物进 useCheckout.itemAvailableStock 是否截 0。
// ---------------------------------------------------------------------------

// 按第 2 步抠出的真实映射规则，构造 handleBuyNow setItem 对 auto -1 sku 的
// 落库快照（只取影响库存推导的字段）。
const buyNowSnapshotForAutoUnlimited = (clamp: (v: unknown) => number, keep: (v: unknown) => number) => ({
  productId: 1,
  skuId: 2,
  fulfillmentType: 'auto',
  skuAutoStockAvailable: clamp(-1), // 组件 :818 原式
  skuManualStockTotal: keep(undefined),
  skuUpstreamStock: keep(undefined),
  skuStockStatus: 'unlimited',
  skuStockQuantityHidden: false,
  skuStockEnforced: true,
  quantity: 1,
})

// 结账侧：从 useCheckout.ts 抠出真实函数，按其自由变量注入依赖。
const checkoutAvailableStock = (item: unknown): number | null => {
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

test('buyNow 快照（auto -1 被截后）进结账 itemAvailableStock：返回 0=售罄——CONFIRMED BUG 端到端成立', () => {
  const clamp = new Function(`return (${fnExpr(quickBuySource, 'normalizeStockNumber')})`)()
  const keep = new Function(`return (${fnExpr(quickBuySource, 'normalizeManualStockTotal')})`)()
  const item = buyNowSnapshotForAutoUnlimited(clamp, keep)
  assert.equal(item.skuAutoStockAvailable, 0, 'precondition: snapshot already truncated by the component')

  const avail = checkoutAvailableStock(item)
  // 修复前期望 0（售罄）。FLIP: 前端修复（auto 字段保 -1 + :1173 走保 -1 归一）
  // 落地后此处应为 null（无限），随 item 快照一起翻转。
  assert.equal(avail, 0, 'CONFIRMED BUG: checkout re-derives available stock as 0 from the buyNow snapshot — sold-out for an unlimited auto product; FLIP to null after the frontend fix')
})

test('对照：即便快照带 -1（修复后形态），useCheckout :1173 的 auto 分支仍会再截一次——两处都要修', () => {
  const avail = checkoutAvailableStock({
    fulfillmentType: 'auto',
    skuAutoStockAvailable: -1,
    skuStockQuantityHidden: false,
    quantity: 1,
  })
  // 钉住 checkout 侧第二处截断（与上游 f17afdd2 修的 itemAvailableStock 同位）。
  // FLIP: 修复后应为 null。
  assert.equal(avail, 0, 'CONFIRMED BUG (second truncation site): itemAvailableStock auto branch clamps a surviving -1 to 0 — the frontend fix must cover BOTH the snapshot mapping and this branch')
})
