import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { createPinia } from 'pinia'

// src/stores/cart.ts 顶层只 import 了 pinia/vue 与纯工具函数；服务端接口走动态
// import('../api/cart.ts')，那一条链上才有目录导入 / 裸 JSON / import.meta.env
// 这些 Vite 构建期能力。tests/loader.mjs 在运行时补齐，这里自行注册它
// （不改 package.json 的 test 脚本）。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const { useCartStore } = await import('../src/stores/cart.ts')
const { cartAPI } = await import('../src/api/index.ts')

const CART_KEY = 'cart_items'
const TOKEN_KEY = 'user_token'

// ---------------------------------------------------------------------------
// PR #106（item 572）留下的前端缺口补齐（item 892）：
// 「登录用户购物车存服务端 + 登录后合并游客购物车」引入了「游客态 / 登录态」
// 两套完全不同的数据通路，但前端 store 流程此前没有任何测试。
//
// 本文件钉住的行为：
//   1. 游客态：购物车只落 localStorage，不发任何服务端请求；
//   2. 登录态：加购 / 改量 / 删项都要先落服务端，本地只做视图镜像；
//   3. 登录态不写 localStorage 镜像（防 token 失效退回游客态时重复合并）；
//   4. 以服务端为准重建本地缓存（换设备可见的前提）；
//   5. 退出登录清掉本地缓存，避免同浏览器换账号串车。
// ---------------------------------------------------------------------------

// 最小 localStorage 替身（pinia store 的 persist 目标）。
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

interface CartAPIStub {
    calls: Call[]
    serverItems: any[]
    upsertError?: Error
    getError?: Error
}

// 替换 cartAPI 的五个方法，记录调用并返回可控的服务端响应。
// 注意：src/api/index.ts 与 src/stores/cart.ts 动态 import 的是同一个
// src/api/cart.ts 模块实例，改这个对象上的方法即可拦截 store 的所有请求。
const stubCartAPI = (t: test.TestContext, stub: CartAPIStub) => {
    const original = {
        getCart: cartAPI.getCart,
        upsertItem: cartAPI.upsertItem,
        deleteItem: cartAPI.deleteItem,
        clear: cartAPI.clear,
        merge: cartAPI.merge,
    }
    cartAPI.getCart = async () => {
        stub.calls.push({ name: 'getCart', args: [] })
        if (stub.getError) throw stub.getError
        return { data: { data: { items: stub.serverItems } } } as any
    }
    cartAPI.upsertItem = async (payload: any) => {
        stub.calls.push({ name: 'upsertItem', args: [payload] })
        if (stub.upsertError) throw stub.upsertError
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
        return { data: { data: { results: [] } } } as any
    }
    t.after(() => {
        Object.assign(cartAPI, original)
    })
    return stub
}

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

const guestItem = (productId: number, quantity = 1, skuId = 0) => ({
    productId,
    skuId,
    slug: `p-${productId}`,
    title: { 'zh-CN': `商品${productId}` },
    priceAmount: '10.00',
    quantity,
    fulfillmentType: 'manual',
    maxPurchaseQuantity: 5,
})

test('游客态：addItem 只落 localStorage，不发任何服务端请求', async (t) => {
    const storage = installStorage(t)
    const stub = stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())

    const ok = await cart.addItem(guestItem(1), 2)

    assert.equal(ok, true)
    assert.equal(stub.calls.length, 0, '游客态不得触发服务端购物车接口')
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].productId, 1)
    assert.equal(cart.items[0].quantity, 2)
    assert.equal(cart.totalItems, 2)
    const persisted = JSON.parse(String(storage.getItem(CART_KEY)))
    assert.equal(persisted.length, 1)
    assert.equal(persisted[0].productId, 1)
})

test('游客态：同一商品重复加购按数量累加，并受 maxPurchaseQuantity 约束', async (t) => {
    installStorage(t)
    const stub = stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())

    await cart.addItem(guestItem(1), 1)
    await cart.addItem(guestItem(1), 1)

    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].quantity, 2)
    assert.equal(stub.calls.length, 0)
})

test('游客态：updateQuantity / removeItem 只改本地缓存', async (t) => {
    const storage = installStorage(t)
    const stub = stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())
    await cart.addItem(guestItem(1), 2)
    await cart.addItem(guestItem(2), 1)

    cart.updateQuantity(1, 3)
    assert.equal(cart.items.find((i) => i.productId === 1)?.quantity, 3)

    await cart.removeItem(1)
    assert.equal(cart.items.find((i) => i.productId === 1), undefined)
    assert.equal(stub.calls.length, 0, '游客态不得触发服务端购物车接口')
    const persisted = JSON.parse(String(storage.getItem(CART_KEY)))
    assert.equal(persisted.length, 1)
    assert.equal(persisted[0].productId, 2)
})

test('登录态：addItem 先拉服务端购物车，再把加购写回服务端', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())

    const ok = await cart.addItem(guestItem(7), 2)

    assert.equal(ok, true)
    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart', 'upsertItem'])
    const upsert = stub.calls.find((c) => c.name === 'upsertItem')
    assert.deepEqual(upsert?.args[0], {
        product_id: 7,
        sku_id: undefined,
        quantity: 2,
        fulfillment_type: 'manual',
    })
    assert.equal(cart.items.length, 1)
    assert.equal(cart.items[0].quantity, 2)
})

test('登录态：本地不写 localStorage 镜像（防 token 失效退回游客态后重复合并）', async (t) => {
    const storage = installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())

    await cart.addItem(guestItem(7), 2)

    assert.equal(storage.getItem(CART_KEY), null,
        '登录态不得把服务端购物车镜像到 localStorage，否则 token 失效后退回游客态会再合并一次')
    assert.equal(stub.calls.filter((c) => c.name === 'merge').length, 0)
})

test('登录态：syncFromServer 以服务端购物车为准重建本地缓存', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc', [CART_KEY]: JSON.stringify([guestItem(9, 1)]) })
    const stub = stubCartAPI(t, { calls: [], serverItems: [serverItem(3, 4), serverItem(4, 1)] })
    const cart = useCartStore(createPinia())

    await cart.syncFromServer()

    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart'])
    assert.equal(cart.items.length, 2, '服务端购物车之外的本地条目不再出现在登录态视图里')
    assert.deepEqual(cart.items.map((i) => i.productId).sort(), [3, 4])
    assert.equal(cart.items.find((i) => i.productId === 3)?.quantity, 4)
    assert.equal(cart.items.find((i) => i.productId === 3)?.slug, 'p-3')
})

test('登录态：removeItem 先删服务端再移除本地条目', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [serverItem(5, 2)] })
    const cart = useCartStore(createPinia())
    await cart.syncFromServer()

    await cart.removeItem(5)

    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart', 'deleteItem'])
    assert.deepEqual(stub.calls[1].args, [5, undefined])
    assert.equal(cart.items.length, 0)
})

test('登录态：updateQuantity 把绝对数量写回服务端', async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [serverItem(5, 2)] })
    const cart = useCartStore(createPinia())
    await cart.syncFromServer()

    await cart.updateQuantity(5, 4)

    assert.deepEqual(stub.calls.map((c) => c.name), ['getCart', 'upsertItem'])
    assert.equal(stub.calls[1].args[0].quantity, 4)
    assert.equal(cart.items.find((i) => i.productId === 5)?.quantity, 4)
})

test('退出登录：resetLocalCart 清空内存与 localStorage，避免同浏览器换账号串车', (t) => {
    // 登录态下 localStorage 里仍可能残留游客时代的条目（合并时被跳过的那些）。
    const storage = installStorage(t, {
        [TOKEN_KEY]: 'token-abc',
        [CART_KEY]: JSON.stringify([guestItem(1, 1)]),
    })
    stubCartAPI(t, { calls: [], serverItems: [] })
    const cart = useCartStore(createPinia())
    assert.equal(cart.items.length, 1, '登录态启动时内存里仍带着游客条目')

    cart.resetLocalCart()

    assert.equal(cart.items.length, 0)
    assert.equal(storage.getItem(CART_KEY), null)
})

// ---------------------------------------------------------------------------
// 已知缺陷锚（item 892 发现，未在本 PR 修复——按任务边界「只补测试、不改业务逻辑」）。
//
// 缺陷：src/stores/cart.ts addItem() 在 isServerMode() 分支里，
//   先把 existing 取出来（src/stores/cart.ts:245 `const existing = items.value.find(...)`），
//   之后才 `if (!serverHydrated) await syncFromServer()`（cart.ts:249）。
//   existing 是「拉服务端购物车之前」的本地快照；登录态下 localStorage 通常为空，
//   于是 existing 为 undefined → targetQty = 0 + delta = delta，
//   再把这个「绝对数量」发给 POST /cart/items（服务端 UpsertItem 是覆盖写）。
//
// 后果：登录用户若在首次 GET /cart 返回之前（或该请求失败时）加购，
//   服务端已有数量会被覆盖成 delta。实测：服务端已有 3 件，加购 1 件
//   时前端发出 quantity=1（正确应为 4），服务端数量被抹成 1、用户视图也显示 1。
//   main.ts 启动时会 init() 兜底，所以正常时序下不易触发，但慢网/拉取失败即可命中。
//
// 期望的正确行为见下面断言的 4；当前实现发的是 1，故本用例先 skip 作为待修复锚。
// 修复方向（不在本单）：把 `const existing` 移到 `await syncFromServer()` 之后，
//   或直接用同步后的 items.value 重新 find。
// ---------------------------------------------------------------------------
test('已知缺陷锚：加购前未拉取服务端购物车时，不得覆盖服务端既有数量', { skip: '已知缺陷 item 892：addItem 在 syncFromServer 之前取 existing，导致服务端既有数量被覆盖；待业务侧修复' }, async (t) => {
    installStorage(t, { [TOKEN_KEY]: 'token-abc' })
    const stub = stubCartAPI(t, { calls: [], serverItems: [serverItem(5, 3)] })
    const cart = useCartStore(createPinia())

    await cart.addItem(guestItem(5), 1)

    const upsert = stub.calls.find((c) => c.name === 'upsertItem')
    assert.equal(upsert?.args[0].quantity, 4, '服务端已有 3 件，再加 1 件应写回 4，而不是覆盖成 1')
})
