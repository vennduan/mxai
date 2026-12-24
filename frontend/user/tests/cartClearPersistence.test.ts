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
// 「清空购物车」在登录态下走 DELETE /cart（后端 Cart repository 的 ClearByUser），
// 但前端此前没有任何测试保证：
//   1. clear() 真的把删除发到了服务端（而不是只清空内存视图，换设备又冒出来）；
//   2. 清空后重新拉取服务端，购物车仍是空的（持久化层确实被清掉）；
//   3. 游客态 clear() 不发服务端请求，只把 localStorage 落成空数组。
// 后端 gormstore.ClearByUser 的持久化行为另见
// internal/modules/cart/infrastructure/gormstore/store_clear_test.go。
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

const serverItem = (productId: number, quantity: number) => ({
    product_id: productId,
    sku_id: 0,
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

// 一个可变的、模拟服务端持久化仓储：clear() 之后 getCart() 返回空。
const installFakeServerCart = (t: test.TestContext, initialItems: any[]) => {
    const server = { items: [...initialItems], calls: [] as string[] }
    const original = {
        getCart: cartAPI.getCart,
        upsertItem: cartAPI.upsertItem,
        deleteItem: cartAPI.deleteItem,
        clear: cartAPI.clear,
        merge: cartAPI.merge,
    }
    cartAPI.getCart = async () => {
        server.calls.push('getCart')
        return { data: { data: { items: server.items } } } as any
    }
    cartAPI.upsertItem = async () => {
        server.calls.push('upsertItem')
        return { data: { data: { updated: true } } } as any
    }
    cartAPI.deleteItem = async () => {
        server.calls.push('deleteItem')
        return { data: { data: { deleted: true } } } as any
    }
    cartAPI.clear = async () => {
        server.calls.push('clear')
        // ClearByUser 持久化：清空后服务端不再有任何条目。
        server.items = []
        return { data: { data: { cleared: true } } } as any
    }
    cartAPI.merge = async () => {
        server.calls.push('merge')
        return { data: { data: { results: [] } } } as any
    }
    t.after(() => {
        Object.assign(cartAPI, original)
    })
    return server
}

test('登录态：clear 把删除发到服务端（DELETE /cart），不是只清内存视图', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const server = installFakeServerCart(t, [serverItem(1, 2), serverItem(2, 3)])
    const cart = useCartStore(createPinia())
    await cart.syncFromServer()
    assert.equal(cart.items.length, 2)

    await cart.clear()

    assert.deepEqual(server.calls, ['getCart', 'clear'], '清空必须真正调用服务端 DELETE /cart')
    assert.equal(cart.items.length, 0)
})

test('登录态：clear 之后重新拉取服务端，购物车仍为空（持久化层确实被清掉）', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const server = installFakeServerCart(t, [serverItem(1, 2)])
    const cart = useCartStore(createPinia())
    await cart.syncFromServer()

    await cart.clear()
    // 模拟换设备 / 刷新页面后重新以服务端为准拉取。
    await cart.syncFromServer()

    assert.equal(cart.items.length, 0, '重新拉取后不得再出现已清空的条目')
    assert.equal(cart.totalItems, 0)
    assert.deepEqual(server.items, [])
})

test('游客态：clear 不发服务端请求，只把 localStorage 落成空数组', async (t) => {
    const storage = installStorage(t, { [CART_KEY]: JSON.stringify([{ productId: 1, skuId: 0, slug: 'p-1', title: {}, priceAmount: '1.00', quantity: 2 }]) })
    const server = installFakeServerCart(t, [])
    const cart = useCartStore(createPinia())
    assert.equal(cart.items.length, 1)

    await cart.clear()

    assert.deepEqual(server.calls, [], '游客态不得发服务端购物车请求')
    assert.equal(cart.items.length, 0)
    assert.equal(storage.getItem(CART_KEY), '[]')
    // 重新加载 store（等价于刷新页面）后仍为空。
    const reloaded = useCartStore(createPinia())
    assert.equal(reloaded.items.length, 0)
})
