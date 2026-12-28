import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'

// 详情页 og:image 绝对化（#155 og:image 链路的另一半，run 派活）。
//
// 现网证据：渲染后详情页 DOM 的 og:image content 是相对路径
//   /uploads/product/2026-12-108487de-...png
// 而社交抓取器不解析相对路径 ⇒ 拿不到图。成因是 useProductDetail 的自有 useHead
// 链路（约 :613 / :627）直接推 images.value[0]，绕过了 usePageSeo 里已有的
// resolveImage + baseUrl 口径（把相对路径拼成 brand.site_url 打头的绝对 URL）。
//
// 本文件在**真实运行** useProductDetail 这条路径上钉死修复后的行为：
//   详情页有商品首图（相对）        → og:image / twitter:image 输出绝对 URL
//   无图                            → 完全不输出 og:image / twitter:image
//   首图已是绝对 URL                → 原样输出，不二次拼接
//   拼接用的是 brand.site_url 口径  → 换 site_url，前缀随之变
// 复用 tests/loader.mjs 的运行时补齐 + unhead shim（与 ogImageFallback 同法）。

register(new URL('./loader.mjs', import.meta.url) as unknown as string)

// stores/app 顶层 detectLocale() 会读 localStorage，Node 下先装最小替身。
const installStorage = (initial: Record<string, string> = {}) => {
  const values = new Map(Object.entries(initial))
  const fake = {
    getItem: (k: string) => (values.has(k) ? values.get(k)! : null),
    setItem: (k: string, v: string) => void values.set(k, String(v)),
    removeItem: (k: string) => void values.delete(k),
    clear: () => void values.clear(),
    get length() { return values.size },
  }
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: fake })
  return () => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous)
    else Reflect.deleteProperty(globalThis, 'localStorage')
  }
}

type Tag = { name?: string; property?: string; content: string }

const { createPinia } = await import('pinia')
const { createSSRApp, h, defineComponent } = await import('vue')
const { createI18n } = await import('vue-i18n')
const { createRouter, createMemoryHistory } = await import('vue-router')
const { renderToString } = await import('vue/server-renderer')
const { useAppStore } = await import('../src/stores/app.ts')
const { useProductDetail } = await import('../src/composables/useProductDetail.ts')

const BLANK_ROUTES = [{ path: '/:slug(.*)', name: 'product-detail', component: { render: () => h('div') } }]

/**
 * 真正跑一遍 useProductDetail：在 SSR 组件 setup 里调用它，抓出它注册的
 * useHead meta 工厂（og:type=product 那条），注入商品与站点配置后求值。
 */
const renderDetailTags = (
  product: any,
  brand: { site_url: string },
): Tag[] => {
  const uninstall = installStorage({ locale: 'zh-CN' })
  try {
    globalThis.__UNHEAD_ENTRIES__ = []
    const pinia = createPinia()
    const i18n = createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': {} } })
    const router = createRouter({ history: createMemoryHistory(), routes: BLANK_ROUTES })

    let detail: any = null
    const Probe = defineComponent({
      setup() {
        detail = useProductDetail()
        return () => h('div')
      },
    })
    const app = createSSRApp(Probe)
    app.use(pinia)
    app.use(i18n)
    app.use(router)

    // useHead 在 setup 阶段就注册，工厂是惰性求值；renderToString 触发 setup。
    void renderToString(app)

    const store = useAppStore(pinia)
    store.config = { brand: { site_name: 'AISubs', ...brand } }
    detail.product.value = product

    const entries = globalThis.__UNHEAD_ENTRIES__ as any[]
    const factory = entries
      .map((entry) => entry.meta)
      .filter((meta) => typeof meta === 'function')
      .map((meta) => meta as () => Tag[])
      .find((fn) => {
        try {
          return fn().some((tag) => tag.property === 'og:type' && tag.content === 'product')
        } catch {
          return false
        }
      })
    assert.ok(factory, '未抓到详情页的 useHead meta 工厂（og:type=product）')
    return factory()
  } finally {
    uninstall()
  }
}

const pick = (tags: Tag[], key: 'og:image' | 'twitter:image') =>
  tags.filter((tag) => (key === 'og:image' ? tag.property : tag.name) === key)

const PRODUCT_IMG = '/uploads/product/2026-12-108487de-bbb9-4766-b734-f91301fcef52.png'
const detailProduct = (images: string[]) => ({
  id: 1,
  slug: 'gpt-plus-topup',
  title: { 'zh-CN': 'ChatGPT Plus 代充' },
  images,
  price_amount: '199.00',
})

// ① 商品首图是相对路径 → og:image / twitter:image 必须补成绝对 URL。
test('详情页首图为相对路径时 og:image 输出绝对 URL（不再原样推相对路径）', () => {
  const tags = renderDetailTags(detailProduct([PRODUCT_IMG]), { site_url: 'https://aisubs.xyz' })
  for (const key of ['og:image', 'twitter:image'] as const) {
    const nodes = pick(tags, key)
    assert.equal(nodes.length, 1, `${key} 应只有一个节点，实际 ${nodes.length}`)
    assert.equal(
      nodes[0]!.content,
      `https://aisubs.xyz${PRODUCT_IMG}`,
      `${key} 应为 brand.site_url 打头的绝对 URL（现网缺陷：输出相对路径）`,
    )
    assert.match(nodes[0]!.content, /^https:\/\//, `${key} 必须是绝对 URL，抓取器不解析相对路径`)
  }
})

// ② 无图 → 不输出 og:image / twitter:image，也不输出空 content。
test('详情页无商品图时不输出 og:image / twitter:image', () => {
  for (const images of [[], [''], ['   ']]) {
    const tags = renderDetailTags(detailProduct(images), { site_url: 'https://aisubs.xyz' })
    assert.deepEqual(pick(tags, 'og:image'), [], `无图时仍输出了 og:image: ${JSON.stringify(images)}`)
    assert.deepEqual(pick(tags, 'twitter:image'), [], `无图时仍输出了 twitter:image: ${JSON.stringify(images)}`)
    assert.equal(
      tags.some((tag) => tag.content !== undefined && String(tag.content).trim() === ''
        && (tag.property === 'og:image' || tag.name === 'twitter:image')),
      false,
      '不得输出空 content 的 og:image / twitter:image',
    )
  }
})

// ③ 首图已是绝对 URL → 原样输出，不被二次拼接站点前缀。
test('详情页首图已是绝对 URL 时原样输出，不二次拼接', () => {
  const absolute = 'https://cdn.example.test/share.png'
  const tags = renderDetailTags(detailProduct([absolute]), { site_url: 'https://aisubs.xyz' })
  assert.deepEqual(pick(tags, 'og:image').map((tag) => tag.content), [absolute])
  assert.deepEqual(pick(tags, 'twitter:image').map((tag) => tag.content), [absolute])
})

// ④ 拼接用的是 brand.site_url 口径（换站点前缀，绝对 URL 的域名随之变）。
test('详情页 og:image 拼接用 brand.site_url 口径', () => {
  const tags = renderDetailTags(detailProduct([PRODUCT_IMG]), { site_url: 'https://example.io' })
  assert.deepEqual(pick(tags, 'og:image').map((tag) => tag.content), [`https://example.io${PRODUCT_IMG}`])
})
