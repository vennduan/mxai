import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { createPinia, setActivePinia } from 'pinia'

// src/router/index.ts 依赖 createWebHistory（要 window/location/history），
// 还要经过 src/templates/registry.ts 的 import.meta.glob（Vite 编译期指令）。
// tests/loader.mjs 补齐后者，前者用最小 DOM 替身补齐。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const TOKEN_KEY = 'user_token'

// ---------------------------------------------------------------------------
// PR #106（item 572）留下的前端缺口补齐（item 892）：
// 购物车服务端化之后，/cart 同时服务两种身份：
//   - 游客：购物车在 localStorage（游客下单流程的前提，不能强制登录）；
//   - 登录用户：购物车在服务端（换设备可见）。
// 路由级鉴权必须保证「游客仍能进购物车页」，同时不放宽真正需要登录的页面。
//
// 这里跑的是真实的前端路由守卫（src/router/index.ts 的 beforeEach），
// 断言的是「导航后落在哪个路由」这一具体行为，而不是「有没有调用某个函数」。
// ---------------------------------------------------------------------------

// 最小 DOM 替身：vue-router 的 createWebHistory 需要 window.history /
// window.location / 全局 location / history / document。
const installDom = (t: test.TestContext) => {
    const location = {
        href: 'http://localhost/',
        pathname: '/',
        search: '',
        hash: '',
        host: 'localhost',
        assign() { },
        replace() { },
    }
    const history = {
        state: null as any,
        length: 1,
        scrollRestoration: 'manual',
        pushState(state: any) { this.state = state; this.length += 1 },
        replaceState(state: any) { this.state = state },
        go() { },
        back() { },
        forward() { },
    }
    // vue-router 的 createWebHistory / 滚动恢复会在 document 上取
    // documentElement.style、addEventListener 等；这里给最小可用的替身，
    // 让导航完整跑完（不抛错进 triggerError），页面滚动本身是 no-op。
    const document = {
        documentElement: { style: {} as Record<string, unknown> },
        querySelector: () => null,
        getElementById: () => null,
        addEventListener() { },
        removeEventListener() { },
    }
    const previous = {
        window: Object.getOwnPropertyDescriptor(globalThis, 'window'),
        location: Object.getOwnPropertyDescriptor(globalThis, 'location'),
        history: Object.getOwnPropertyDescriptor(globalThis, 'history'),
        document: Object.getOwnPropertyDescriptor(globalThis, 'document'),
    }
    Object.defineProperty(globalThis, 'window', {
        configurable: true,
        value: { history, location, addEventListener() { }, removeEventListener() { }, scrollRestoration: 'manual', scrollTo() { }, scrollX: 0, scrollY: 0 },
    })
    Object.defineProperty(globalThis, 'location', { configurable: true, value: location })
    Object.defineProperty(globalThis, 'history', { configurable: true, value: history })
    Object.defineProperty(globalThis, 'document', { configurable: true, value: document })
    t.after(() => {
        for (const [key, descriptor] of Object.entries(previous)) {
            if (descriptor) Object.defineProperty(globalThis, key, descriptor)
            else Reflect.deleteProperty(globalThis, key)
        }
    })
}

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

// 每次导航都用全新的 pinia，让 userAuth store 重新按 localStorage 判定登录态。
const prepareNavigation = async (authed: boolean) => {
    const pinia = createPinia()
    setActivePinia(pinia)
    const { useAppStore } = await import('../src/stores/app.ts')
    // 站点配置预置：守卫里 config 非空就不会阻塞导航去等真实接口。
    useAppStore(pinia).config = { template_mode: 'classic' }
    if (authed) localStorage.setItem(TOKEN_KEY, 'token-abc')
    else localStorage.removeItem(TOKEN_KEY)
    return pinia
}

const navigate = async (router: any, path: string) => {
    await router.push(path)
    await router.isReady()
    return router.currentRoute.value
}

test('路由级鉴权：游客访问 /cart 不被踢去登录页（游客购物车必须可用）', async (t) => {
    installDom(t)
    installStorage(t)
    const { default: router } = await import('../src/router/index.ts')
    await prepareNavigation(false)

    const route = await navigate(router, '/cart')

    assert.equal(route.path, '/cart', '游客必须能直接进购物车页')
    assert.equal(route.name, 'cart')
})

test('路由级鉴权：登录用户访问 /cart 同样直达购物车页', async (t) => {
    installDom(t)
    installStorage(t)
    const { default: router } = await import('../src/router/index.ts')
    await prepareNavigation(true)

    const route = await navigate(router, '/cart')

    assert.equal(route.path, '/cart')
    assert.equal(route.name, 'cart')
})

test('路由级鉴权：游客访问需登录页面 → 跳转登录页并带 redirect 回跳参数', async (t) => {
    installDom(t)
    installStorage(t)
    const { default: router } = await import('../src/router/index.ts')
    await prepareNavigation(false)

    const route = await navigate(router, '/me')

    assert.equal(route.path, '/auth/login')
    assert.equal(route.query.redirect, '/me', '登录后必须能跳回原页面')
})

test('路由级鉴权：登录用户访问登录页 → 跳回个人中心（不重复登录）', async (t) => {
    installDom(t)
    installStorage(t)
    const { default: router } = await import('../src/router/index.ts')
    await prepareNavigation(true)

    const route = await navigate(router, '/auth/login')

    assert.equal(route.path, '/me/orders')
})

test('路由级鉴权：登录用户访问需登录页面 → 直接放行', async (t) => {
    installDom(t)
    installStorage(t)
    const { default: router } = await import('../src/router/index.ts')
    await prepareNavigation(true)

    const route = await navigate(router, '/me')

    assert.equal(route.path, '/me')
})
