import { computed } from 'vue'
import { useHead } from '@unhead/vue'
import { useAppStore } from '../stores/app'
import { getImageUrl } from '../utils/image'

export interface PageSeoOptions {
  /** 页面专属标题；若与站点名相同，仅展示站点名 */
  title?: () => string | undefined | null
  /** 页面描述；缺省时回落到站点全局描述 */
  description?: () => string | undefined | null
  /** 分享图：可填绝对 URL、相对路径或上传图 key（自动走 getImageUrl） */
  image?: () => string | undefined | null
  /** 规范化路径（如 /products/foo），缺省时取当前 location.pathname */
  canonicalPath?: () => string | undefined | null
  /** og:type，默认 website */
  type?: () => string | undefined | null
  /** 标识页面不该被索引（私密页/动态查询页） */
  noindex?: () => boolean
}

const trimSlashEnd = (s: string) => s.replace(/\/+$/, '')

/**
 * 分享图拼接的唯一口径（详情页 og:image 亦复用，勿另起第二套）：
 * 绝对 URL 原样返回；相对路径拼到站点地址后面；拼不出就原样返回，由调用方决定省略。
 */
export const resolveImage = (raw: string, baseUrl: string): string => {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  if (/^https?:\/\//i.test(trimmed)) return trimmed
  // 优先走 getImageUrl 处理 uploads 路径，得到的可能是相对 /uploads/...
  const resolved = getImageUrl(trimmed) || trimmed
  if (/^https?:\/\//i.test(resolved)) return resolved
  if (baseUrl && resolved.startsWith('/')) return baseUrl + resolved
  return resolved
}

/** 站点地址口径：brand.site_url 去尾斜杠，缺省回落 window.location.origin。 */
export const resolveSeoBaseUrl = (config: any): string => {
  const fromConfig = trimSlashEnd(String(config?.brand?.site_url || '').trim())
  if (fromConfig) return fromConfig
  if (typeof window !== 'undefined') return trimSlashEnd(window.location.origin)
  return ''
}

export function usePageSeo(options: PageSeoOptions = {}) {
  const appStore = useAppStore()

  const baseUrl = computed(() => resolveSeoBaseUrl(appStore.config))

  const siteName = computed(() => {
    const lang = appStore.locale
    const seo = appStore.config?.seo
    const localized = seo?.title?.[lang]
    if (localized && String(localized).trim()) return String(localized).trim()
    return String(appStore.config?.brand?.site_name || '').trim()
  })

  const siteDescription = computed(() => {
    const lang = appStore.locale
    const seo = appStore.config?.seo
    const localized = seo?.description?.[lang]
    return localized ? String(localized).trim() : ''
  })

  const defaultImage = computed(() => {
    // 兜底分享图复用品牌 Logo（item 928 口径 B1）：seo.default_og_image 会被后端
    // site_normalize 整体清掉、后台也没有输入框，恒为空；brand.site_logo 站徽已在位。
    const logo = String(appStore.config?.brand?.site_logo || '').trim()
    if (!logo) return ''
    const resolved = resolveImage(logo, baseUrl.value)
    // og:image 必须是绝对 URL（抓取器不解析相对路径）；拼不出绝对地址就不输出该标签。
    return /^https?:\/\//i.test(resolved) ? resolved : ''
  })

  const pageTitle = computed(() => {
    const raw = options.title?.()
    return raw ? String(raw).trim() : ''
  })

  const fullTitle = computed(() => {
    if (pageTitle.value && siteName.value && pageTitle.value !== siteName.value) {
      return `${pageTitle.value} - ${siteName.value}`
    }
    return pageTitle.value || siteName.value || undefined
  })

  const fullDescription = computed(() => {
    const pageDesc = options.description?.()
    if (pageDesc && String(pageDesc).trim()) return String(pageDesc).trim()
    return siteDescription.value || undefined
  })

  const fullCanonical = computed(() => {
    const explicit = options.canonicalPath?.()
    let path = explicit && String(explicit).trim() ? String(explicit).trim() : ''
    if (!path && typeof window !== 'undefined') path = window.location.pathname
    if (!path) path = '/'
    if (!path.startsWith('/')) path = '/' + path
    if (!baseUrl.value) return path
    return baseUrl.value + path
  })

  const fullImage = computed(() => {
    const raw = options.image?.()
    if (raw && String(raw).trim()) {
      return resolveImage(String(raw), baseUrl.value) || undefined
    }
    if (defaultImage.value) {
      return resolveImage(defaultImage.value, baseUrl.value) || undefined
    }
    return undefined
  })

  useHead({
    title: () => fullTitle.value,
    link: () => {
      if (!fullCanonical.value) return []
      return [{ key: 'canonical', rel: 'canonical', href: fullCanonical.value }]
    },
    meta: () => {
      const tags: Array<{ name?: string; property?: string; content: string }> = []

      if (options.noindex?.()) {
        tags.push({ name: 'robots', content: 'noindex, nofollow' })
      }

      if (fullDescription.value) {
        tags.push({ name: 'description', content: fullDescription.value })
      }

      const ogType = (options.type?.() && String(options.type()).trim()) || 'website'
      tags.push({ property: 'og:type', content: ogType })
      if (fullTitle.value) tags.push({ property: 'og:title', content: fullTitle.value })
      if (fullDescription.value) tags.push({ property: 'og:description', content: fullDescription.value })
      if (fullCanonical.value) tags.push({ property: 'og:url', content: fullCanonical.value })
      if (fullImage.value) tags.push({ property: 'og:image', content: fullImage.value })
      if (siteName.value) tags.push({ property: 'og:site_name', content: siteName.value })

      tags.push({ name: 'twitter:card', content: 'summary_large_image' })
      if (fullTitle.value) tags.push({ name: 'twitter:title', content: fullTitle.value })
      if (fullDescription.value) tags.push({ name: 'twitter:description', content: fullDescription.value })
      if (fullImage.value) tags.push({ name: 'twitter:image', content: fullImage.value })

      return tags
    },
  })
}
