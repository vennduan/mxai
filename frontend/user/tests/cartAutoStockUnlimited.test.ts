import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { createPinia } from 'pinia'
import { useCartStore } from '../src/stores/cart.ts'

// src/utils/cartStock.ts 顶层 import 了 `../api`（目录导入）+ 间接链上
// `../i18n`（裸 JSON 导入）与 `import.meta.env` —— 这些是 Vite 构建期能力，
// Node ESM 直接跑不了。tests/loader.mjs 在运行时补齐这三种解析，
// 这里自行注册它（不改 package.json 的 test 脚本）。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const { refreshCartStockSnapshots } = await import('../src/utils/cartStock.ts')
const { productAPI } = await import('../src/api/index.ts')

// ---------------------------------------------------------------------------
// 上游 v1.6.2 f17afdd2 对应场景的回归锚（item 686，测试 10）：自动交付商品
// 的无限库存标记（auto_stock_available = -1）在购物车快照里被截成 0，
// 结算按「售罄」处理。
//
// 我方现状（已核实）：
//   - Go 侧链路是通的：adapter（internal/upstream/adapter.go:104）约定
//     stock_quantity=-1=无限，sync 落库原样保留（sync.go:175/732/739/791），
//     public_stock.go decorateUpstreamStock 对 -1 落 AutoStockAvailable=-1
//     并报 stock_status=unlimited。
//   - 前端快照链路逐处截断：stores/cart.ts 的 normalizeOptionalStockNumber
//     （allowUnlimited=false，-1 → 0）作用于 addItem/reload/patchItem 三处；
//     utils/cartStock.ts:123 refreshCartStockSnapshots 的
//     normalizeStockNumber(-1) → 0；composables/useCart.ts:158 与
//     useCheckout.ts:1173 的 itemAvailableStock 对 auto 分支
//     normalizeStockNumber(-1) → 0。上游 f17afdd2 正是修这几处
//     （publicStock.ts 增加 normalizeAutoStock/resolveAutoStockLimit）。
//
// 本文件只新增测试，不改生产代码。所有断言钉住当前（修复前）行为：
// 误报售罄 = 证实上游场景在本仓库成立。修复 PR 落地后把各条
// `CONFIRMED BUG` 注释处的期望翻转成 -1（并删除「确认缺陷」措辞）。
// ---------------------------------------------------------------------------

const CART_KEY = 'cart_items'

// 最小 localStorage 替身（pinia store 的 persist 目标）。
const makeStorage = (initial: Record<string, string> = {}) => {
    const values = new Map(Object.entries(initial))
    return {
        getItem: (k: string) => (values.has(k) ? values.get(k)! : null),
        setItem: (k: string, v: string) => void values.set(k, v),
        removeItem: (k: string) => void values.delete(k),
        clear: () => void values.clear(),
    }
}

const installStorage = (t: test.TestContext, initial?: Record<string, string>) => {
    const fake = makeStorage(initial)
    const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
    Object.defineProperty(globalThis, 'localStorage', {
        configurable: true,
        value: fake,
    })
    t.after(() => {
        if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
        else Reflect.deleteProperty(globalThis, 'localStorage')
    })
    return fake
}

// 一个 auto（自动交付）商品的购物车项：上游无限库存 → skuAutoStockAvailable=-1。
// （上游履约商品最终以 auto 形态卖给买家时，public_stock.go decorateUpstreamStock
//  在 sm.UpstreamStock==-1 时落 sku.AutoStockAvailable=-1、stock_status='unlimited'。）
const unlimitedAutoItem = {
    productId: 1,
    skuId: 2,
    slug: 'auto-unlimited',
    title: { 'zh-CN': '自动发货无限库存' },
    priceAmount: '1.00',
    quantity: 1,
    fulfillmentType: 'auto',
    skuAutoStockAvailable: -1,
    skuStockStatus: 'unlimited',
    maxPurchaseQuantity: 3,
}

test('修复前行为锚：addItem 把 auto 无限库存 -1 截成 0（快照链路第一处截断）', (t) => {
    installStorage(t)
    const cart = useCartStore(createPinia())

    cart.addItem({ ...unlimitedAutoItem })

    const row = cart.items[0]
    assert.ok(row, 'item must be stored')
    assert.equal(row.fulfillmentType, 'auto')
    // 缺陷断言：-1 被截成 0（对照：upstream 类型的 -1 走 allowUnlimited=true，不受影响）
    assert.equal(row.skuAutoStockAvailable, 0, 'CONFIRMED BUG: auto unlimited (-1) truncated to 0 on addItem — flip to -1 when the fix lands')
    assert.equal(row.skuUpstreamStock, undefined)
    assert.equal(row.skuManualStockTotal, undefined)
})

test('修复前行为锚：localStorage 重载（loadCartItems）同样截断 -1', (t) => {
    // 预置一份「-1 原样存在」的购物车持久化（代表后端真实下发/修复后写入的快照）。
    installStorage(t, {
        [CART_KEY]: JSON.stringify([unlimitedAutoItem]),
    })

    const restored = useCartStore(createPinia())
    const row = restored.items[0]
    assert.ok(row, 'item must be restored')
    assert.equal(row.skuAutoStockAvailable, 0, 'CONFIRMED BUG: persisted -1 truncated to 0 on reload — flip to -1 when the fix lands')
})

test('修复前行为锚：patchItem（refreshCartStockSnapshots 的写回路径）把 -1 抹成 0', (t) => {
    installStorage(t)
    const cart = useCartStore(createPinia())
    cart.addItem({ ...unlimitedAutoItem, skuAutoStockAvailable: undefined })

    // 模拟库存刷新拿到 API 返回 -1 后 patchItem 写回。
    cart.patchItem(1, 2, { skuAutoStockAvailable: -1 })

    assert.equal(cart.items[0]?.skuAutoStockAvailable, 0, 'CONFIRMED BUG: patchItem truncates -1 to 0 — flip to -1 when the fix lands')
})

test('修复前行为锚：refreshCartStockSnapshots 用 normalizeStockNumber(-1)=0 覆盖快照', async (t) => {
    const storage = installStorage(t)

    // mock productAPI.detail：后端 public_stock.go 对 -1 落
    // auto_stock_available=-1（stock_status=unlimited）。
    const previousDetail = productAPI.detail
    productAPI.detail = (slug: string) => Promise.resolve({
        data: {
            data: {
                id: 1,
                slug: 'auto-unlimited',
                fulfillment_type: 'auto',
                stock_display_mode: 'exact',
                skus: [{
                    id: 2,
                    is_active: true,
                    auto_stock_available: -1,
                    stock_status: 'unlimited',
                    stock_display_mode: 'exact',
                }],
            },
        },
    })
    t.after(() => {
        productAPI.detail = previousDetail
    })

    const cart = useCartStore(createPinia())
    cart.addItem({ ...unlimitedAutoItem })

    await refreshCartStockSnapshots({
        items: cart.items,
        patchItem: (productId, skuId, patch) => cart.patchItem(productId, skuId, patch),
    })

    assert.equal(cart.items[0]?.skuAutoStockAvailable, 0, 'CONFIRMED BUG: snapshot refresh truncates -1 to 0 — flip to -1 when the fix lands')
    assert.ok(String(storage.getItem(CART_KEY) || '').includes('"skuAutoStockAvailable":0'), 'truncated 0 must be persisted')
})

test('对照组：upstream 类型的 -1 有 allowUnlimited=true 不被截断——证明截断是 auto 专属', (t) => {
    installStorage(t)
    const cart = useCartStore(createPinia())

    cart.addItem({
        ...unlimitedAutoItem,
        fulfillmentType: 'upstream',
        skuUpstreamStock: -1,
        skuAutoStockAvailable: undefined,
    })

    assert.equal(cart.items[0]?.skuUpstreamStock, -1, 'upstream -1 survives (allowUnlimited=true)')
})
