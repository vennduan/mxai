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

const { refreshCartStockSnapshots, resolveAutoStockLimit } = await import('../src/utils/cartStock.ts')
const { productAPI } = await import('../src/api/index.ts')

// ---------------------------------------------------------------------------
// item 691 修复后护栏：自动交付（auto）商品的无限库存标记（-1）
// 沿「快照 → store → 展示 → 结账可用量」全链不被截断，结账侧对 -1 判为「无限」，
// 真 0 仍判「售罄」。若四处修复回退成本测试即红。
//
// 对应修复点：
//   - stores/cart.ts：normalizeOptionalStockNumber(auto, allowUnlimited=true) 三处
//   - utils/cartStock.ts：refreshCartStockSnapshots 用 normalizeAutoStock 保 -1
//   - useCart.ts / useCheckout.ts：auto 分支走 resolveAutoStockLimit（-1 → null）
// ---------------------------------------------------------------------------

const CART_KEY = 'cart_items'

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
    Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: fake })
    t.after(() => {
        if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
        else Reflect.deleteProperty(globalThis, 'localStorage')
    })
    return fake
}

// 一个 auto 商品的购物车项：上游无限库存 → skuAutoStockAvailable = -1。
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

// --- 修复点 1：store 三处归一（addItem / loadCartItems / patchItem）保留 -1 ---

test('addItem 保留 auto 无限库存 -1（不再截成 0）', (t) => {
    installStorage(t)
    const cart = useCartStore(createPinia())
    cart.addItem({ ...unlimitedAutoItem })

    const row = cart.items[0]
    assert.ok(row, 'item must be stored')
    assert.equal(row.fulfillmentType, 'auto')
    assert.equal(row.skuAutoStockAvailable, -1, 'auto unlimited (-1) must survive addItem')
})

test('localStorage 重载（loadCartItems）保留持久化的 -1', (t) => {
    installStorage(t, { [CART_KEY]: JSON.stringify([unlimitedAutoItem]) })
    const restored = useCartStore(createPinia())
    assert.equal(restored.items[0]?.skuAutoStockAvailable, -1, 'persisted -1 must survive reload')
})

test('patchItem（refreshCartStockSnapshots 写回路径）保留 -1，真 0 仍为 0', (t) => {
    installStorage(t)
    const cart = useCartStore(createPinia())
    cart.addItem({ ...unlimitedAutoItem, skuAutoStockAvailable: undefined })

    cart.patchItem(1, 2, { skuAutoStockAvailable: -1 })
    assert.equal(cart.items[0]?.skuAutoStockAvailable, -1, 'patchItem must keep -1')

    cart.patchItem(1, 2, { skuAutoStockAvailable: 0 })
    assert.equal(cart.items[0]?.skuAutoStockAvailable, 0, 'patchItem must keep真 0 (sold out)')
})

// --- 修复点 2：refreshCartStockSnapshots 覆盖快照时保留 -1 ---

test('refreshCartStockSnapshots 用后端下发的 -1 覆盖快照（不再截成 0）', async (t) => {
    installStorage(t)
    const previousDetail = productAPI.detail
    productAPI.detail = () => Promise.resolve({
        data: {
            data: {
                id: 1,
                slug: 'auto-unlimited',
                fulfillment_type: 'auto',
                stock_display_mode: 'exact',
                skus: [{ id: 2, is_active: true, auto_stock_available: -1, stock_status: 'unlimited', stock_display_mode: 'exact' }],
            },
        },
    })
    t.after(() => { productAPI.detail = previousDetail })

    const cart = useCartStore(createPinia())
    cart.addItem({ ...unlimitedAutoItem, skuAutoStockAvailable: undefined })

    await refreshCartStockSnapshots({
        items: cart.items,
        patchItem: (productId, skuId, patch) => cart.patchItem(productId, skuId, patch),
    })

    assert.equal(cart.items[0]?.skuAutoStockAvailable, -1, 'snapshot refresh must keep -1')
})

// --- 修复点 3/4：auto 可用量解析 —— -1 → null(无限)，真 0 → 0(售罄) ---

test('resolveAutoStockLimit：-1 → null（无限），真 0 → 0（售罄），正数原样', () => {
    // 无限：-1 / '-1' → null（不受库存上限约束，可过结账）
    assert.equal(resolveAutoStockLimit(-1), null)
    assert.equal(resolveAutoStockLimit('-1'), null)
    // 真 0 仍售罄：不能被当成无限
    assert.equal(resolveAutoStockLimit(0), 0)
    assert.equal(resolveAutoStockLimit('0'), 0)
    // 正常数量原样保留
    assert.equal(resolveAutoStockLimit(7), 7)
    assert.equal(resolveAutoStockLimit(undefined), 0)
    assert.equal(resolveAutoStockLimit(-2), 0, '非 -1 的负数仍收敛为 0（售罄），不是无限')
})
