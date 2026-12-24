import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { createPinia } from 'pinia'

// src/stores/cart.ts 的服务端请求走动态 import('../api/cart.ts')，那条链上才有
// 目录导入 / 裸 JSON / import.meta.env 这些 Vite 构建期能力。
// tests/loader.mjs 在运行时补齐，这里自行注册它（不改 package.json 的 test 脚本）。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const { useCartStore } = await import('../src/stores/cart.ts')
const { cartAPI } = await import('../src/api/index.ts')

const CART_KEY = 'cart_items'
const TOKEN_KEY = 'user_token'

// ---------------------------------------------------------------------------
// PR #106（item 572）留下的前端缺口补齐（item 892）：
// 「登录后把游客 localStorage 购物车一次性合并进服务端购物车」这条链路上，
// 前端此前只有 utils/cartServer.ts 的纯函数单测（mapServerCartItem /
// buildMergePayload / remainingLocalItemsAfterMerge），store 层的合并流程
// （分支走向、本地残留、服务端为准）没有任何测试。
//
// 合并流程的分支（以 src/stores/cart.ts mergeGuestCartIntoServer 为准）：
//   1. 未登录（游客态）        → 直接返回，不发任何请求，本地条目不动；
//   2. 登录态 + 本地购物车为空 → 只 GET /cart，不发 POST /cart/merge；
//   3. 登录态 + 本地条目全部非法（productId<=0 / quantity<=0）
//                             → 合并载荷为空，不发 POST /cart/merge，本地条目原样保留；
//   4. 服务端逐条返回 status=merged
//                             → 该条目并入服务端，从 localStorage 移除，
//                                最终数量以服务端为准；
//   5. 服务端逐条返回 status=skipped（带 reason）
//                             → 该条目继续留在 localStorage，且合并后仍出现在购物车里
//                                （下架 / 库存不足 / 购买上下限等原因不得让用户静默丢单）。
//   附：合并请求失败 → 本地条目不得丢失（登录不阻塞、本地不清）。
//
// 服务端的 reason 取值见 internal/modules/cart/application/types.go：
//   invalid_item / product_unavailable / sku_required / sku_invalid /
//   fulfillment_invalid / stock_insufficient / min_purchase_not_met /
//   max_purchase_exceeded
// ---------------------------------------------------------------------------

const makeStorage = (initial: Record<string, string> = {}) => {
    const values = new Map(Object.entries(initial))
    return {
        getItem: (k: string) => (values.has(k) ? values.get(k)! : null),
        setItem: (k: string, v: string) => void values.set(k, v),
        removeItem: (k: string) => void values.delete(k),
        clear: () => void values.clear(),
        get length() { return values.size },
    }
}

const installStorage = (t: test.TestContext, initial: Record<string, string> = {}) => {
    const fake = makeStorage(initial)
    const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
    Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: fake })
    t.after(() => {
        if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
        else Reflect.deleteProperty(globalThis, 'localStorage')
    })
    return fake
}

type Call = { name: string; args: any[] }

interface MergeStub {
    calls: Call[]
    serverItems: any[]
    results: any[]
    mergeError?: Error
}

const stubCartAPI = (t: test.TestContext, stub: MergeStub) => {
    const original = {
        getCart: cartAPI.getCart,
        upsertItem: cartAPI.upsertItem,
        deleteItem: cartAPI.deleteItem,
        clear: cartAPI.clear,
        merge: cartAPI.merge,
    }
    cartAPI.getCart = async () => {
        stub.calls.push({ name: 'getCart', args: [] })
        return { data: { data: { items: stub.serverItems } } } as any
    }
    cartAPI.upsertItem = async (payload: any) => {
        stub.calls.push({ name: 'upsertItem', args: [payload] })
        return { data: { data: { updated: true } } } as any
    }
    cartAPI.deleteItem = async (productId: number, skuId?: number) => {
        stub.calls.push({ name: 'deleteItem', args: [productId, skuId] })
        return { data: { data: { deleted: true } } } as any
    }
    cartAPI.clear = async () => {
        stub.calls.push({ name: 'clear', args: [] })
        return { data: { data: { cleared: true } } } as any
    }
    cartAPI.merge = async (items: any) => {
        stub.calls.push({ name: 'merge', args: [items] })
        if (stub.mergeError) throw stub.mergeError
        return { data: { data: { results: stub.results } } } as any
    }
    t.after(() => {
        Object.assign(cartAPI, original)
    })
    return stub
}

const localItem = (productId: number, quantity = 1, skuId = 0) => ({
    productId,
    skuId,
    slug: `p-${productId}`,
    title: { 'zh-CN': `商品${productId}` },
    priceAmount: '10.00',
    quantity,
    fulfillmentType: 'manual',
    maxPurchaseQuantity: 5,
})

const serverItem = (productId: number, quantity: number, skuId = 0) => ({
    product_id: productId,
    sku_id: skuId,
    quantity,
    fulfillment_type: 'manual',
    unit_price: '10.00',
    original_price: '10.00',
    currency: 'CNY',
    product: {
        slug: `p-${productId}`,
        title: { 'zh-CN': `商品${productId}` },
        price_amount: '10.00',
        images: [`/uploads/p${productId}.png`],
        purchase_type: 'member',
        min_purchase_quantity: 1,
        max_purchase_quantity: 5,
        fulfillment_type: 'manual',
        is_active: true,
    },
})

const localCartJson = (items: any[]) => JSON.stringify(items)

test('分支 1：未登录（游客态）调用合并 → 不发任何请求，本地条目原样保留', async (t) => {
    const storage = installStorage(t, { [CART_KEY]: localCartJson([localItem(1, 2)]) })
    const stub = stubCartAPI(t, { calls: [], serverItems: [], results: [] })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    assert.deepEqual(stub.calls, [], '游客态不得发起合并请求')
    assert.equal(storage.getItem(CART_KEY), localCartJson([localItem(1, 2)]), '游客态本地购物车不得被改动')
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].quantity, 2)
})

test('分支 2：登录态但本地购物车为空 → 只拉服务端购物车，不发合并请求', async (t) => {
    const storage = installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [serverItem(3, 2)], results: [] })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart'], '本地为空时不应再发 POST /cart/merge')
    assert.equal(storage.getItem(CART_KEY), null)
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].productId, 3)
    assert.equal(cart.items[0].quantity, 2)
})

test('分支 3：本地条目全部非法 → 合并载荷为空，不发合并请求，本地条目原样保留', async (t) => {
    // 数量为 0 的条目过不了 buildMergePayload 的过滤（quantity>0），合并载荷为空。
    const invalid = [
        { ...localItem(5, 0) },
        { ...localItem(6, 0) },
    ]
    const storage = installStorage(t, { [TOKEN_KEY]: 'token-abc', [CART_KEY]: localCartJson(invalid) })
    const stub = stubCartAPI(t, { calls: [], serverItems: [], results: [] })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart'], '载荷为空时不应再发 POST /cart/merge')
    const persisted = JSON.parse(String(storage.getItem(CART_KEY)))
    assert.equal(persisted.length, 2, '非法条目也不得被静默丢掉')
    assert.deepEqual(persisted.map((i: any) => i.productId), [5, 6])
})

test('分支 4：服务端返回 merged → 该条目从 localStorage 移除，数量以服务端为准', async (t) => {
    const storage = installStorage(t, {
        [TOKEN_KEY]: 'token-abc',
        [CART_KEY]: localCartJson([localItem(1, 2)]),
    })
    const stub = stubCartAPI(t, {
        calls: [],
        serverItems: [serverItem(1, 3)],
        results: [{ product_id: 1, sku_id: 0, status: 'merged', quantity: 3 }],
    })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    assert.deepEqual(stub.calls.map((c) => c.name), ['merge', 'getCart'])
    assert.deepEqual(stub.calls[0].args[0], [{ product_id: 1, sku_id: undefined, quantity: 2 }])
    assert.equal(storage.getItem(CART_KEY), null, '已并入服务端的条目必须从本地移除')
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].productId, 1)
    assert.equal(cart.items[0].quantity, 3, '最终数量以服务端为准')
})

// 分支 5：服务端逐条返回 skipped（带 reason）→ 条目留在本地，且合并后仍在购物车里。
// 服务端的 reason 取值见 internal/modules/cart/application/types.go，
// 这里逐个 reason 跑一遍，确保任何一种跳过原因都不会让用户静默丢单。
const SKIP_REASONS = [
    'invalid_item',
    'product_unavailable',
    'sku_required',
    'sku_invalid',
    'fulfillment_invalid',
    'stock_insufficient',
    'min_purchase_not_met',
    'max_purchase_exceeded',
]

for (const reason of SKIP_REASONS) {
    test(`分支 5：服务端返回 skipped(${reason}) → 条目保留在本地且合并后仍可见`, async (t) => {
        const storage = installStorage(t, {
            [TOKEN_KEY]: 'token-abc',
            [CART_KEY]: localCartJson([localItem(2, 1)]),
        })
        const stub = stubCartAPI(t, {
            calls: [],
            serverItems: [],
            results: [{ product_id: 2, sku_id: 0, status: 'skipped', reason, quantity: 0 }],
        })
        const cart = useCartStore(createPinia())

        await cart.mergeGuestCartIntoServer()

        const persisted = JSON.parse(String(storage.getItem(CART_KEY)))
        assert.equal(persisted.length, 1, `reason=${reason} 时本地条目不得丢失`)
        assert.equal(persisted[0].productId, 2)
        assert.equal(cart.items.length, 1, `reason=${reason} 时购物车里仍应看得到该条目`)
        assert.equal(cart.items[0].productId, 2)
        assert.equal(cart.items[0].quantity, 1)
    })
}

test('分支 5/4 混合：merged 的条目从本地移除，skipped 的条目留在本地并回到购物车', async (t) => {
    const storage = installStorage(t, {
        [TOKEN_KEY]: 'token-abc',
        [CART_KEY]: localCartJson([localItem(1, 2), localItem(2, 1)]),
    })
    const stub = stubCartAPI(t, {
        calls: [],
        serverItems: [serverItem(1, 5)],
        results: [
            { product_id: 1, sku_id: 0, status: 'merged', quantity: 5 },
            { product_id: 2, sku_id: 0, status: 'skipped', reason: 'stock_insufficient', quantity: 0 },
        ],
    })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    const persisted = JSON.parse(String(storage.getItem(CART_KEY)))
    assert.equal(persisted.length, 1)
    assert.equal(persisted[0].productId, 2, '只有 skipped 的条目留在本地')
    assert.deepEqual(cart.items.map((i) => i.productId).sort(), [1, 2], '购物车里同时有服务端条目与被跳过的本地条目')
    assert.equal(cart.items.find((i) => i.productId === 1)?.quantity, 5)
    assert.equal(cart.items.find((i) => i.productId === 2)?.quantity, 1)
})

test('合并请求失败 → 不阻塞登录，本地条目不得丢失', async (t) => {
    const storage = installStorage(t, {
        [TOKEN_KEY]: 'token-abc',
        [CART_KEY]: localCartJson([localItem(1, 2)]),
    })
    const stub = stubCartAPI(t, {
        calls: [],
        serverItems: [],
        results: [],
        mergeError: new Error('network down'),
    })
    const cart = useCartStore(createPinia())

    await cart.mergeGuestCartIntoServer()

    assert.equal(storage.getItem(CART_KEY), localCartJson([localItem(1, 2)]), '合并失败时本地条目必须原样保留')
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].quantity, 2)
})
