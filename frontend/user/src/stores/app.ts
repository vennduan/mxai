import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { configAPI } from '../api'
import { applyCustomScripts } from '../utils/customScripts'
import { getImageUrl } from '../utils/image'
import { getLocalizedText } from '../utils/resellerSiteConfig'
import { detectLocale, setI18nLocale } from '../i18n'
import { useHead } from '@unhead/vue'

export const useAppStore = defineStore('app', () => {
    // 与 vue-i18n 复用同一套语言检测逻辑，避免首次访问时
    // UI 语言（vue-i18n）与商品多语言取值（appStore.locale）不一致
    const locale = ref(detectLocale())
    const config = ref<any>(null)
    const loading = ref(false)
    // 后台加载的站点配置失败标记：首屏不因此阻塞，只在页面内给出可重试的提醒
    const configError = ref(false)
    // config 请求进行中（含后台加载）：页面内重试按钮据此禁用，而不去触发全屏遮罩
    const configFetching = ref(false)
    // 进行中的 config 请求：守卫里后台发起后，页面 onMounted 再调用时复用它，
    // 避免同一时刻重复请求，也避免页面等一个与守卫无关的第二次请求
    let pendingConfig: Promise<void> | null = null
    // 服务器与客户端的时间偏移量（毫秒），serverTime = clientTime + offset
    const serverTimeOffset = ref(0)
    const siteIconHref = computed(() => {
        const siteIcon = String(config.value?.brand?.site_icon || '').trim()
        return siteIcon ? getImageUrl(siteIcon) : '/dj.svg'
    })
    const isResellerTenant = computed(() => {
        return String(config.value?.tenant?.mode || '').trim().toLowerCase() === 'reseller'
    })
    const canAccessResellerConsole = computed(() => !!config.value && !isResellerTenant.value)

    // 设置语言：同时驱动 vue-i18n（内部按需加载语言包）
    const setLocale = (newLocale: string) => {
        locale.value = newLocale
        localStorage.setItem('locale', newLocale)
        void setI18nLocale(newLocale)
    }

    // 全局 head 默认值（标题/描述/keywords/favicon/html lang）。
    // canonical / og / twitter 等页面级别字段交由各页面通过 usePageSeo 接管，
    // 避免与页面级 useHead 冲突或产生重复标签。
    useHead({
        htmlAttrs: { lang: computed(() => locale.value) },
        title: () => {
            const seo = config.value?.seo
            const lang = locale.value
            const localized = getLocalizedText(seo?.title, lang)
            if (localized) return String(localized).trim() || undefined
            const siteName = String(config.value?.brand?.site_name || '').trim()
            return siteName || undefined
        },
        link: () => [{ key: 'favicon', rel: 'icon', href: siteIconHref.value }],
        meta: () => {
            const seo = config.value?.seo
            if (!seo) return []
            const lang = locale.value
            const tags: Array<{ name?: string; property?: string; content: string }> = []
            const keywords = getLocalizedText(seo.keywords, lang)
            if (keywords) {
                tags.push({ name: 'keywords', content: keywords })
            }
            const description = getLocalizedText(seo.description, lang)
            if (description) {
                tags.push({ name: 'description', content: description })
            }
            return tags
        }
    })

    // 更新SEO信息 (向后兼容的方法)
    const applySEO = () => {
        // 由于 useHead 已经是响应式的，这里不再需要显式调用
        // 留空函数以防其他组件出错
    }

    // 加载全局配置
    // options.background: 不置 loading（不走全屏遮罩），失败也不抛给调用方。
    // 浏览类路由（首页/商品列表/详情）用这个模式，让首屏与 config 解耦。
    const loadConfig = async (force = false, options: { background?: boolean } = {}) => {
        const background = Boolean(options.background)
        if (!force) {
            if (config.value) {
                applySEO()
                applyCustomScripts(config.value?.scripts)
                return
            }
            if (pendingConfig) {
                // 已有请求在飞（可能来自后台加载）。前台调用（结算/支付/登录）仍需要等待态：
                // 复用请求减少一次网络往返，但 loading 必须由前台调用自己置上，
                // 否则页面会在 config 未到时先渲染出"无可用支付方式"之类的空态。
                // 后台调用则直接等，不惊动全屏遮罩。
                if (!background) {
                    loading.value = true
                    try {
                        await pendingConfig
                    } finally {
                        loading.value = false
                    }
                } else {
                    await pendingConfig
                }
                return
            }
        }
        if (!force && !background) loading.value = true
        const run = async () => {
            configFetching.value = true
            try {
                const requestTime = Date.now()
                const response = await configAPI.get()
                config.value = response.data.data
                configError.value = false
                // 计算服务器与客户端的时间偏移量
                if (config.value?.server_time) {
                    const responseTime = Date.now()
                    const roundTripTime = responseTime - requestTime
                    const estimatedServerNow = config.value.server_time + roundTripTime / 2
                    serverTimeOffset.value = estimatedServerNow - responseTime
                }
                applySEO()
                applyCustomScripts(config.value?.scripts)
                // Print version to console
                if (config.value?.app_version) {
                    console.log(
                        '%c Version %c ' + config.value.app_version + ' %c',
                        'background:#34c759;color:#fff;padding:2px 6px;border-radius:4px 0 0 4px;font-weight:bold;',
                        'background:#1d1d1f;color:#f5f5f7;padding:2px 6px;border-radius:0 4px 4px 0;',
                        'background:transparent;',
                    )
                }
            } catch (error) {
                configError.value = true
                console.error('Failed to load config:', error)
            } finally {
                configFetching.value = false
                if (!force && !background) loading.value = false
            }
        }
        const promise = run()
        if (force) return promise
        let tracked: Promise<void>
        tracked = promise.finally(() => {
            if (pendingConfig === tracked) pendingConfig = null
        })
        pendingConfig = tracked
        return tracked
    }

    // 获取校正后的服务器当前时间（毫秒时间戳）
    const getServerTime = () => Date.now() + serverTimeOffset.value

    // 获取校正后的服务器当前 Date 对象
    const getServerDate = () => new Date(getServerTime())

    return {
        locale,
        config,
        loading,
        configError,
        configFetching,
        serverTimeOffset,
        isResellerTenant,
        canAccessResellerConsole,
        setLocale,
        loadConfig,
        applySEO,
        getServerTime,
        getServerDate,
    }
})
