import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join, relative } from 'node:path'
import { createPinia, setActivePinia } from 'pinia'

// item 1086 · ④：法律页 / 公告 / 博客「入口层」核对（§S-LEGAL）。
//
// 这条守卫只管入口，不管文案：
//   1. 法律/公告/博客这几个路由必须真实存在（不是 not-found 兜底）；
//   2. 前台所有静态入口（router-link 的 to=、导航配置里的 path=）必须解析到真实路由，
//      即「没有死链」；
//   3. 每个法律/公告/博客页面必须至少有一个站内入口，即「页面存在但指不到」也要红；
//   4. classic 与 vault 两套模板的页脚入口集合必须一致（改一个模板别忘了另一个）。
//
// 路由解析用的是 src/router/index.ts 里的真实 router（router.resolve），
// 不是手抄的路径表——手抄的表会和真实路由漂移。

// 顶层的 pinia 导入会把 vue（含 runtime-dom）提前加载：runtime-dom 在模块作用域里
// 读 document.createElement，必须发生在下面 installDom 装 DOM 替身之前。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const here = dirname(fileURLToPath(import.meta.url))
const srcDir = join(here, '..', 'src')

/** 法律 / 公告 / 博客的静态入口路径（模板页脚、导航、注册页都在用）。 */
const LEGAL_PATHS = ['/about', '/terms', '/privacy', '/notice', '/blog'] as const

/** 路由名 → 期望的 router 路由名，防止 /terms /privacy 之类的路径被悄悄改指到别的页。 */
const LEGAL_ROUTE_NAMES: Record<string, string> = {
    '/about': 'about',
    '/terms': 'terms',
    '/privacy': 'privacy',
    '/notice': 'notice',
    '/blog': 'blog',
}

const CLASSIC_FOOTER = join(srcDir, 'components', 'Footer.vue')
const VAULT_LAYOUT = join(srcDir, 'templates', 'vault', 'layout', 'VaultLayout.vue')

// ---------------------------------------------------------------------------
// 源码扫描：收集「静态站内入口目标」
// ---------------------------------------------------------------------------

const collectSourceFiles = (dir: string): string[] => {
    const out: string[] = []
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
        const full = join(dir, entry.name)
        if (entry.isDirectory()) {
            out.push(...collectSourceFiles(full))
        } else if (/\.(vue|ts)$/.test(entry.name)) {
            out.push(full)
        }
    }
    return out
}

/**
 * 取出文件里所有静态站内入口目标：
 *   - 模板里的 router-link to="/xxx"（排除 :to="..." 这类动态绑定）；
 *   - 导航配置对象里的 path: '/xxx'（useNavConfig / Footer quickLinks 等）。
 * 含 ${} 的动态拼接不计入（无法静态判定指向哪条路由）。
 */
const collectEntryTargets = (file: string): string[] => {
    const text = readFileSync(file, 'utf8')
    const targets: string[] = []
    const linkRe = /(?<![:\w])to="(\/[^"]*)"/g
    let match: RegExpExecArray | null
    while ((match = linkRe.exec(text)) !== null) {
        if (!match[1].includes('${')) targets.push(match[1])
    }
    const pathRe = /\bpath:\s*'(\/[^']*)'/g
    while ((match = pathRe.exec(text)) !== null) {
        if (!match[1].includes('${')) targets.push(match[1])
    }
    return targets
}

/** 文件里是否提到某个路径（`to="/x"` 或 `'/x'` 两种写法都算）。 */
const mentionsPath = (file: string, path: string): boolean => {
    const text = readFileSync(file, 'utf8')
    return text.includes(`to="${path}"`) || text.includes(`'${path}'`)
}

// router/index.ts 里的 path: 是路由表本身，不是入口，不能当死链来查。
const sourceFiles = collectSourceFiles(srcDir).filter(
    (file) => !relative(srcDir, file).replace(/\\/g, '/').startsWith('router/'),
)

/** 所有静态入口目标 → 出现位置（去重后的相对路径列表）。 */
const entryTargets = new Map<string, string[]>()
for (const file of sourceFiles) {
    for (const target of collectEntryTargets(file)) {
        const rel = relative(srcDir, file).replace(/\\/g, '/')
        const list = entryTargets.get(target) ?? []
        if (!list.includes(rel)) list.push(rel)
        entryTargets.set(target, list)
    }
}

// ---------------------------------------------------------------------------
// 最小 DOM 替身：vue-router 的 createWebHistory 需要 window/location/history/document。
// ---------------------------------------------------------------------------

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

test('§S-LEGAL: 法律/公告/博客路由存在，且不是 not-found 兜底', async (t) => {
    installDom(t)
    setActivePinia(createPinia())
    const { default: router } = await import('../src/router/index.ts')

    for (const path of LEGAL_PATHS) {
        const resolved = router.resolve(path)
        assert.notEqual(resolved.name, 'not-found', `${path} 落到了 not-found 兜底路由`)
        assert.equal(resolved.name, LEGAL_ROUTE_NAMES[path], `${path} 解析到了意外的路由`)
        assert.ok(resolved.matched.length > 0, `${path} 没有匹配到任何路由记录`)
    }

    // 公告详情走 /blog/:slug（前后端一致：sitemap 也把公告列在 /blog/<slug> 下）
    const detail = router.resolve('/blog/some-notice-slug')
    assert.equal(detail.name, 'blog-detail', '公告详情必须落在 /blog/:slug 上')
})

test('§S-LEGAL: 前台所有静态入口都解析到真实路由（无死链）', async (t) => {
    installDom(t)
    setActivePinia(createPinia())
    const { default: router } = await import('../src/router/index.ts')

    for (const [target, sources] of entryTargets) {
        const resolved = router.resolve(target)
        assert.notEqual(
            resolved.name,
            'not-found',
            `死链：${target}（出现在 ${sources.join(', ')}）落到 not-found 兜底`,
        )
    }
})

test('§S-LEGAL: 每个法律/公告/博客页面至少有一个站内入口（不可指不到）', async (t) => {
    installDom(t)
    setActivePinia(createPinia())
    const { default: router } = await import('../src/router/index.ts')

    for (const path of LEGAL_PATHS) {
        const sources = entryTargets.get(path) ?? []
        assert.ok(
            sources.length > 0,
            `${path} 没有任何静态入口（页面存在但指不到），请在导航或页脚补一条`,
        )
        for (const source of sources) {
            assert.notEqual(
                router.resolve(path).name,
                'not-found',
                `${path}（${source}）指向不存在的路由`,
            )
        }
    }
})

test('§S-LEGAL: classic 与 vault 两套模板的页脚入口集合一致', async (t) => {
    installDom(t)

    for (const path of LEGAL_PATHS) {
        assert.ok(
            mentionsPath(CLASSIC_FOOTER, path),
            `classic 页脚（components/Footer.vue）缺少 ${path} 入口`,
        )
        assert.ok(
            mentionsPath(VAULT_LAYOUT, path),
            `vault 页脚（templates/vault/layout/VaultLayout.vue）缺少 ${path} 入口`,
        )
    }
})
