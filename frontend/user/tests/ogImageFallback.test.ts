import test from 'node:test'
import assert from 'node:assert/strict'
import { register } from 'node:module'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { createPinia, setActivePinia } from 'pinia'

// usePageSeo → stores/app → api → i18n 这条链上有目录导入 / 裸 JSON / import.meta.env
// 这些 Vite 构建期能力，交给 tests/loader.mjs 在运行时补齐（与 cartStoreAuthFlow 同法）。
register(new URL('./loader.mjs', import.meta.url) as unknown as string)

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (rel: string) => readFileSync(join(root, rel), 'utf-8')

// ---------------------------------------------------------------------------
// item 928 / 口径 B1（run241 派活）：主站全站没有 og:image 标签。
// 成因是旧兜底读 seo.default_og_image，而后端 site_normalize 会把该字段整体清掉、
// 后台也没有对应输入框 ⇒ 恒为空 ⇒ usePageSeo 走「无值即不输出」分支。
// 本文件钉死修复后的行为：兜底改读 brand.site_logo，并且
//   1. 有站徽时输出**绝对** URL（og:image 不能是相对路径，抓取器不解析）；
//   2. 拿不到站徽时**整体省略** og:image 标签，绝不输出空 content；
//   3. 商品详情页自有链路（useProductDetail 的 images[0]）不受本次改动影响。
// ---------------------------------------------------------------------------

// stores/app 顶层 detectLocale() 会读 localStorage，Node 下先装最小替身。
const installStorage = (initial: Record<string, string> = {}) => {
  const values = new Map(Object.entries(initial))
  const fake = {
    getItem: (k: string) => (values.has(k) ? values.get(k)! : null),
    setItem: (k: string, v: string) => void values.set(k, v),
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
const uninstallStorage = installStorage({ locale: 'zh-CN' })
test('og:image 兜底链', { after: () => uninstallStorage() }, async () => {

const { usePageSeo } = await import('../src/composables/usePageSeo.ts')
const { useAppStore } = await import('../src/stores/app.ts')

type Tag = { name?: string; property?: string; content: string }

/** 真正跑一遍 usePageSeo：从 unhead shim 记录里取出 meta 工厂并求值。 */
const renderTags = (config: any, options: any = {}): Tag[] => {
  setActivePinia(createPinia())
  const store = useAppStore()
  store.config = config
  const entries = (globalThis as any).__UNHEAD_ENTRIES__ as any[]
  const before = entries.length
  usePageSeo(options)
  const entry = entries.slice(before).at(-1)
  assert.ok(entry, 'usePageSeo 未注册 head 条目')
  const raw = entry.meta
  return (typeof raw === 'function' ? raw() : raw) as Tag[]
}

const ogImage = (tags: Tag[]) => tags.filter((tag) => tag.property === 'og:image')

const LOGO = '/uploads/common/2026/12/f3d37c78-3e75-4485-83be-66fc8129928d.png'
const siteConfig = (over: any = {}) => ({
  brand: { site_name: 'AISubs', site_url: 'https://aisubs.xyz', site_logo: LOGO, ...(over.brand || {}) },
  seo: { title: { 'zh-CN': 'AISubs' }, description: { 'zh-CN': 'AI 订阅充值' } },
  ...over,
})

// ① 站徽在位（现网 brand.site_logo 是相对路径）→ 输出补成绝对 URL 的 og:image。
test('站徽为相对路径时 og:image 输出补成绝对 URL', () => {
  const tags = renderTags(siteConfig())
  const nodes = ogImage(tags)
  assert.equal(nodes.length, 1, `应只有一个 og:image，实际 ${nodes.length}`)
  assert.equal(nodes[0].content, `https://aisubs.xyz${LOGO}`)
  assert.match(nodes[0].content, /^https:\/\//, 'og:image 必须是绝对 URL')
})

test('站徽已是绝对 URL 时原样输出，不再叠加站点前缀', () => {
  const absolute = 'https://cdn.example.test/share.png'
  const tags = renderTags(siteConfig({ brand: { site_logo: absolute } }))
  assert.deepEqual(ogImage(tags).map((tag) => tag.content), [absolute])
})

test('页面自带分享图时优先页面图，站徽只作兜底', () => {
  const tags = renderTags(siteConfig(), { image: () => '/uploads/page.png' })
  assert.deepEqual(
    ogImage(tags).map((tag) => tag.content),
    ['https://aisubs.xyz/uploads/page.png'],
  )
})

// ② 拿不到站徽 → 断言"无标签"，而不是空 content。
test('站徽为空时不存在 og:image 节点（而非空 content）', () => {
  for (const brand of [{ site_logo: '' }, { site_logo: '   ' }, { site_logo: undefined }, {}]) {
    const tags = renderTags(siteConfig({ brand }))
    assert.deepEqual(ogImage(tags), [], `站徽缺失时仍输出了 og:image: ${JSON.stringify(brand)}`)
    assert.equal(
      tags.some((tag) => typeof tag.content === 'string' && tag.content.trim() === '' && tag.property === 'og:image'),
      false,
      '不得输出空 content 的 og:image',
    )
    assert.deepEqual(tags.filter((tag) => tag.name === 'twitter:image'), [], 'twitter:image 应同步省略')
  }
})

test('旧字段 seo.default_og_image 不再被读取（仅保留兼容类型）', () => {
  const tags = renderTags(siteConfig({ brand: { site_logo: '' }, seo: { default_og_image: 'https://stale.test/x.png' } }))
  assert.deepEqual(ogImage(tags), [], '站徽为空时不应回落到已被 normalize 清掉的旧字段')
})

// 绝对 URL 口径的专门用例：拼不出绝对地址就不输出，别把相对路径喂给抓取器。
test('站徽是相对路径但拿不到站点绝对地址时省略 og:image', () => {
  const tags = renderTags(siteConfig({ brand: { site_url: '', site_logo: LOGO } }))
  assert.deepEqual(ogImage(tags), [], '相对路径 og:image 抓取器不解析，必须整体省略')
})

// ③ 商品详情页走自有 useHead 取首图，不回落站徽兜底（后续 PR 修正：首图须经 resolveImage
// 补成绝对 URL，口径复用本文件已验证的 resolveImage / brand.site_url，详见 productDetailOgImage.test.ts）。
test('商品详情页 og:image 仍取商品首图，不受站徽兜底影响', () => {
  const source = read('src/composables/useProductDetail.ts')
  assert.match(source, /seoShareImage\.value/)
  assert.equal(source.includes('usePageSeo('), false, '详情页不应改用 usePageSeo 兜底')
  assert.equal(source.includes('default_og_image'), false)
  assert.equal(source.includes('site_logo'), false, '详情页自有首图链路不应被改成读站徽')
  assert.equal(read('src/composables/usePageSeo.ts').includes('?.default_og_image'), false, '兜底仍读旧字段')
})

})
