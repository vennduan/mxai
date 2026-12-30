import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

// §S-HOMEHERO：首页改版的静态判据（J1 / J2 / J3 / J4 / J6）。
// 运行时判据（J2 canvas 帧、J3/J5 筛选网络序列、J6 computed style）需本地实例 + CDP，见 spec 节。
const here = dirname(fileURLToPath(import.meta.url))
const srcDir = join(here, '..', 'src')
const read = (rel: string) => readFileSync(join(srcDir, rel), 'utf8')
const readLocale = (lang: string) => JSON.parse(read(`i18n/locales/${lang}.json`))

const HOME = read('views/Home.vue')
const VAULT_HOME = read('templates/vault/Home.vue')
const VAULT_HERO = read('templates/vault/components/VaultBannerHero.vue')
const HERO_SCENE = read('components/HeroScene.vue')
const ALL_PRODUCTS = read('components/HomeAllProducts.vue')
const FILTERS = read('composables/useHomeProductFilters.ts')
const STYLE = read('style.css')

const { platformOfSlug, PLATFORM_PREFIXES, PLATFORM_FACETS } = await import('../src/utils/platformFacet.ts')

// H7：现网 35 条商品 slug（逐条核对，全部命中映射表）
const LIVE_SLUGS = [
  'github-copilot-sub', 'suno-sub', 'notion-business-account', 'poe-sub', 'suno-account', 'cursor-pro-sub',
  'grok-account', 'perplexity-pro-sub', 'codex-credit', 'gemini-basic-account', 'midjourney-sub',
  'deepseek-api-50', 'gemini-pro-account', 'grok-premium-sub', 'gemini-api-20', 'claude-shared-account',
  'gemini-advanced-sub', 'claude-api-50', 'claude-max5x-account', 'claude-max20x-sub', 'claude-api-20',
  'claude-pro-account', 'claude-max5x-sub', 'openai-api-100', 'chatgpt-team-account', 'claude-pro-sub',
  'openai-api-50', 'chatgpt-basic-account', 'chatgpt-go-sub', 'openai-api-20', 'chatgpt-pro-account',
  'chatgpt-pro-sub', 'openai-api-5', 'chatgpt-plus-account', 'chatgpt-plus-sub',
]

test('J1 热门商品恰好 5 位：classic 与 vault 渲染源都是 page_size 5', () => {
  for (const [name, src] of [['views/Home.vue', HOME], ['templates/vault/Home.vue', VAULT_HOME]] as const) {
    assert.match(src, /productAPI\.list\(\{ page: 1, page_size: 5 \}\)/, `${name} 热门商品请求 page_size 应为 5`)
    assert.match(src, /\.slice\(0, 5\)/, `${name} 热门商品应截断到 5 条`)
    assert.match(src, /v-for="i in 5"/, `${name} 骨架应为 5 格`)
    assert.doesNotMatch(src, /page_size: 15/, `${name} 不得再请求 15 条`)
  }
  const zh = readLocale('zh-CN').home.featured.title
  const tw = readLocale('zh-TW').home.featured.title
  const en = readLocale('en-US').home.featured.title
  assert.equal(zh, '热门商品')
  assert.equal(tw, '熱門商品')
  assert.equal(en, 'Hot Products')
})

test('J2 hero 建模动画：canvas[data-hero-scene] + 原生 WebGL + rAF + 2D 降级', () => {
  assert.match(HOME, /<HeroScene\s*\/>/)
  assert.match(VAULT_HERO, /<HeroScene\s*\/>/)
  assert.match(HERO_SCENE, /<canvas/)
  assert.match(HERO_SCENE, /data-hero-scene/)
  assert.match(HERO_SCENE, /requestAnimationFrame/)
  assert.match(HERO_SCENE, /getContext\('webgl2'/)
  assert.match(HERO_SCENE, /getContext\('webgl'/)
  assert.match(HERO_SCENE, /getContext\('2d'\)/)
  assert.match(HERO_SCENE, /cancelAnimationFrame/)
  assert.match(HERO_SCENE, /loseContext/)
  assert.match(HERO_SCENE, /prefers-reduced-motion: reduce/)
  // 零依赖：不得引入 three 等动画库
  assert.doesNotMatch(HERO_SCENE, /from ['"](three|gsap|@tresjs)/)
  // hero 不再依赖 banner 是否存在
  assert.doesNotMatch(HOME.slice(HOME.indexOf('<!-- ==================== CARD MODE'), HOME.indexOf('id="featured"')), /v-if="showHeroSection"/)
  assert.doesNotMatch(VAULT_HERO, /v-if="showHeroSection"/)
})

test('J3 全部商品 + 分类筛选：状态与「全部分类」项，请求带 category_id', () => {
  assert.match(HOME, /<HomeAllProducts/)
  assert.match(VAULT_HOME, /<HomeAllProducts/)
  assert.match(ALL_PRODUCTS, /home\.allProducts\.allCategories/)
  assert.match(ALL_PRODUCTS, /data-category-option="all"/)
  assert.match(FILTERS, /selectedCategoryId/)
  assert.match(FILTERS, /params\.category_id = selectedCategoryId\.value/)
  assert.match(FILTERS, /productAPI\.list\(params\)/)
  // 平台维度：全部平台 + 前端过滤
  assert.match(ALL_PRODUCTS, /home\.allProducts\.allPlatforms/)
  assert.match(FILTERS, /platformOfSlug\(product\?\.slug\)/)
  // 失败态与空态分离
  assert.match(ALL_PRODUCTS, /t\('products\.loadFailed'\)/)
  assert.match(ALL_PRODUCTS, /t\('products\.emptyFiltered'\)/)
})

test('J4 平台维度映射：14 个前缀、35 个现网 slug、未知返回 null、最长前缀优先', () => {
  const expected: Record<string, string> = {
    'github-copilot-sub': 'github-copilot',
    'chatgpt-plus-sub': 'chatgpt',
    'claude-pro-sub': 'claude',
    'gemini-api-20': 'gemini',
    'grok-account': 'grok',
    'suno-sub': 'suno',
    'cursor-pro-sub': 'cursor',
    'perplexity-pro-sub': 'perplexity',
    'midjourney-sub': 'midjourney',
    'poe-sub': 'poe',
    'notion-business-account': 'notion',
    'deepseek-api-50': 'deepseek',
    'openai-api-5': 'openai',
    'codex-credit': 'openai',
  }
  for (const [slug, key] of Object.entries(expected)) {
    assert.equal(platformOfSlug(slug), key, `${slug} 应映射到 ${key}`)
  }
  // 表里 14 个前缀全部登记
  const prefixes = PLATFORM_PREFIXES.map((entry) => entry.prefix).sort()
  assert.deepEqual(prefixes, [
    'chatgpt-', 'claude-', 'codex-', 'cursor-', 'deepseek-', 'gemini-', 'github-copilot-',
    'grok-', 'midjourney-', 'notion-', 'openai-', 'perplexity-', 'poe-', 'suno-',
  ])
  // 平台值显示文案（三语一致）
  const labels = Object.fromEntries(PLATFORM_FACETS.map((facet) => [facet.key, facet.label]))
  assert.equal(labels['github-copilot'], 'GitHub Copilot')
  assert.equal(labels.openai, 'OpenAI')
  assert.equal(PLATFORM_FACETS.length, 13, 'codex- 与 openai- 共用一个平台值 OpenAI')
  // 现网 35 条全部有平台值
  assert.equal(LIVE_SLUGS.length, 35)
  for (const slug of LIVE_SLUGS) {
    assert.notEqual(platformOfSlug(slug), null, `${slug} 不应为 null`)
  }
  // 未知前缀返回 null
  assert.equal(platformOfSlug('unknown-thing'), null)
  assert.equal(platformOfSlug(''), null)
  assert.equal(platformOfSlug(null), null)
  assert.equal(platformOfSlug(undefined), null)
  // 最长前缀优先：github-copilot- 必须排在所有前缀之前
  assert.equal(PLATFORM_PREFIXES[0].prefix, 'github-copilot-')
  assert.equal(platformOfSlug('github-copilot-enterprise'), 'github-copilot')
  assert.equal(platformOfSlug('codex-whatever'), 'openai')
})

test('J6 logo 容器 .theme-wordmark：无边框、无背景色、无 ::before、无 box-shadow', () => {
  const blockStart = STYLE.indexOf('.theme-wordmark {')
  assert.ok(blockStart >= 0)
  const blockEnd = STYLE.indexOf('}', blockStart)
  const block = STYLE.slice(blockStart, blockEnd)
  assert.doesNotMatch(block, /\bborder\b/, '.theme-wordmark 规则块内不得出现 border')
  assert.doesNotMatch(block, /background-color/)
  assert.doesNotMatch(block, /box-shadow/)

  // 全部 .theme-wordmark 相关规则（不含 .theme-wordmark-text）里不得有 ::before 与 box-shadow
  const related = STYLE.split('\n')
    .map((line, i) => ({ line, i }))
    .filter(({ line }) => line.includes('theme-wordmark') && !line.includes('theme-wordmark-text'))
  for (const { line } of related) {
    assert.doesNotMatch(line, /::before/, '.theme-wordmark 不得有 ::before 角标')
    assert.doesNotMatch(line, /box-shadow/, '.theme-wordmark 不得有 box-shadow')
  }
  // 规则块内不得出现 background（背景色）
  for (const match of STYLE.matchAll(/\.theme-wordmark(?::hover)?\s*\{([^}]*)\}/g)) {
    assert.doesNotMatch(match[1], /background/, '.theme-wordmark 不得设置背景')
  }
  // 键盘可达性保留
  assert.match(STYLE, /\.theme-wordmark:focus-visible\s*\{[^}]*outline/)
})
