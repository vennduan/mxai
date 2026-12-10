import { computed, defineComponent, h, shallowRef, watch, type Component } from 'vue'
import { useAppStore } from '../stores/app'

/**
 * 店面模板系统（站长全局切换 · 渐进并行迁移）
 *
 * - 当前激活模板优先级：本地预览覆盖(?template=) > 站点全局配置(storefront_template) > 上次访问时的模板 > 默认 classic
 * - classic 沿用现有 ../views/*，vault 落在 ./vault/*；vault 缺页时自动回退 classic，
 *   因此可以一页一页地把新设计搬进 vault，旧站全程可用。
 */

export type StorefrontTemplate = 'classic' | 'vault'

export const STOREFRONT_TEMPLATES: StorefrontTemplate[] = ['classic', 'vault']
export const DEFAULT_TEMPLATE: StorefrontTemplate = 'classic'

const OVERRIDE_KEY = 'dj-storefront-template'
// 站点配置是异步拿到的；记住上次生效的模板，配置返回前先按它渲染，避免每次打开都先闪一下 classic 外壳
const REMEMBER_KEY = 'dj-storefront-template-last'

const isTemplate = (value: unknown): value is StorefrontTemplate =>
    typeof value === 'string' && (STOREFRONT_TEMPLATES as string[]).includes(value)

const readOverride = (): StorefrontTemplate | null => {
    try {
        const value = localStorage.getItem(OVERRIDE_KEY)
        return isTemplate(value) ? value : null
    } catch {
        return null
    }
}

const readRemembered = (): StorefrontTemplate | null => {
    try {
        const value = localStorage.getItem(REMEMBER_KEY)
        return isTemplate(value) ? value : null
    } catch {
        return null
    }
}

let rememberedTemplate = typeof window === 'undefined' ? null : readRemembered()

/** 站点配置返回后调用：记住这次生效的模板，供下次打开时在配置返回前使用。 */
export const rememberTemplate = (value: unknown): void => {
    if (!isTemplate(value) || value === rememberedTemplate) return
    rememberedTemplate = value
    try {
        localStorage.setItem(REMEMBER_KEY, value)
    } catch {
        /* localStorage 不可用时忽略 */
    }
}

/**
 * 预览用：URL 带 ?template=vault / ?template=classic 时持久化到 localStorage，
 * ?template=reset 清除覆盖。站长正式切换走站点配置，不依赖此入口。
 * 在 app 挂载前调用一次即可。
 */
export const initTemplateOverride = (): void => {
    if (typeof window === 'undefined') return
    try {
        const param = new URLSearchParams(window.location.search).get('template')
        if (param === 'reset') {
            localStorage.removeItem(OVERRIDE_KEY)
        } else if (isTemplate(param)) {
            localStorage.setItem(OVERRIDE_KEY, param)
        }
    } catch {
        /* localStorage 不可用时忽略 */
    }
}

/** 当前激活的店面模板。 */
export const getActiveTemplate = (): StorefrontTemplate => {
    const override = readOverride()
    if (override) return override
    try {
        const appStore = useAppStore()
        const fromConfig = appStore.config?.storefront_template
        if (isTemplate(fromConfig)) return fromConfig
    } catch {
        /* pinia 尚未就绪时退回默认 */
    }
    return rememberedTemplate ?? DEFAULT_TEMPLATE
}

// vault 模板页面（按需动态加载）。key 形如 './vault/Home.vue'
const vaultViews = import.meta.glob('./vault/**/*.vue')

type ViewLoader = () => Promise<unknown>

const resolveModule = (mod: unknown): Component => {
    const candidate = mod as { default?: Component } | Component
    return ((candidate as { default?: Component }).default ?? candidate) as Component
}

/**
 * 路由页面外壳：先同步渲染（顶栏/页脚立刻可用），页面 chunk 在组件内自行加载。
 *
 * 不能把页面直接注册成「导航时解析的异步 loader」：那样 router 会等页面 chunk 和
 * 守卫里的 config 请求一起完成才渲染，首屏被全屏遮罩占住。这里把「选哪个模板页」
 * 变成响应式 —— config 晚到时模板会跟着切换，而不是在首次解析后锁死。
 */
const createTemplateView = (pick: () => { name: string; classicLoader: ViewLoader }): Component =>
    defineComponent({
        name: 'TemplateView',
        inheritAttrs: false,
        setup(_props, { attrs }) {
            const appStore = useAppStore()
            const page = shallowRef<Component | null>(null)
            // 读取 config 让模板切换（vault/classic）能触发重新解析
            const template = computed(() => {
                void appStore.config
                return getActiveTemplate()
            })
            const target = computed(() => {
                const { name, classicLoader } = pick()
                const vaultLoader = template.value === 'vault' ? vaultViews[`./vault/${name}.vue`] : undefined
                return { key: `${template.value}:${name}`, loader: vaultLoader ?? classicLoader }
            })
            let token = 0
            watch(
                target,
                async ({ loader }: { key: string; loader: ViewLoader }) => {
                    const current = ++token
                    try {
                        const mod = await loader()
                        if (current === token) page.value = resolveModule(mod)
                    } catch (error) {
                        // chunk 加载失败（离线 / 部署后旧 chunk 失效）由 ErrorBoundary 之外也不至于卡空屏：
                        // 保持上一份页面，浏览器返回时 router 会重试导航。
                        console.error('Failed to load route view:', error)
                    }
                },
                { immediate: true },
            )
            return () => (page.value ? h(page.value, attrs) : null)
        },
    })

/**
 * 路由 view 解析器：vault 模板下若存在同名页面则用 vault 版，否则回退传入的 classic loader。
 * 用法：`component: templateView('Home', () => import('../views/Home.vue'))`
 */
export const templateView = (name: string, classicLoader: ViewLoader): Component =>
    createTemplateView(() => ({ name, classicLoader }))

/**
 * 同一路由按站点配置切换页面（如 /products 在 list 模式下复用首页）。
 * resolveName 在渲染期间读取 config，config 晚到时会重新解析。
 */
export const switchTemplateView = (
    resolveName: () => string,
    loaders: Record<string, ViewLoader>,
): Component =>
    createTemplateView(() => {
        const name = resolveName()
        return { name, classicLoader: loaders[name] ?? Object.values(loaders)[0] as ViewLoader }
    })
