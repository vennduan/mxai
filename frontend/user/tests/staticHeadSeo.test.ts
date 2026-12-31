import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

import {
  renderStaticHead,
  resolveStaticHeadDefaults,
  loadStaticHeadDefaults,
} from '../build/staticHead.ts'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (rel: string) => readFileSync(join(root, rel), 'utf-8')
const readJson = (rel: string) => JSON.parse(read(rel))

const defaults = loadStaticHeadDefaults(join(root, 'src/i18n/locales/zh-CN.json'))

test('§S-STATICHEAD J1 构建期从 zh-CN locale 同源注入静态 title 与 description', () => {
  const zh = readJson('src/i18n/locales/zh-CN.json')
  assert.equal(defaults.title, zh.common.siteName)
  assert.equal(defaults.description, zh.footer.description)
  assert.ok(defaults.title.trim().length > 0)
  assert.ok(defaults.description.trim().length > 0)

  const html = renderStaticHead(read('index.html'), defaults)
  const titleMatch = html.match(/<title>([^<]*)<\/title>/i)
  assert.ok(titleMatch, '构建后应存在 <title>')
  assert.equal(titleMatch![1].trim(), zh.common.siteName)
  const descMatch = html.match(/<meta\s+name="description"\s+content="([^"]*)"\s*\/?>/i)
  assert.ok(descMatch, '构建后应存在 meta description')
  assert.equal(descMatch![1].trim(), zh.footer.description)

  // SPA 挂载点与脚本注入方式不变
  assert.equal(html.includes('<div id="app"></div>'), true)
  assert.equal(html.includes('src="/src/main.ts"'), true)
  assert.equal(html.includes('data-cfasync="false"'), true)
})

test('§S-STATICHEAD J1 不静态注入 canonical（防误伤子路由）', () => {
  const html = renderStaticHead(read('index.html'), defaults)
  assert.equal(/rel=["']canonical["']/i.test(html), false, '静态产物不应含 canonical')
  assert.equal(/rel=["']canonical["']/i.test(read('index.html')), false)

  // 运行时仍由 usePageSeo 按当前路径写 canonical
  const seo = read('src/composables/usePageSeo.ts')
  assert.equal(seo.includes("rel: 'canonical'"), true)
  assert.equal(seo.includes('window.location.pathname'), true)

  // 模板若被误加 canonical，构建必须失败
  assert.throws(
    () => renderStaticHead('<head><title></title><link rel="canonical" href="/" /></head>', defaults),
    /canonical/,
  )
})

test('§S-STATICHEAD J1 已有非空 title 时拒绝注入（防第二套文案漂移）', () => {
  assert.throws(
    () => renderStaticHead('<head><title>写死的第二套文案</title></head>', defaults),
    /第二套文案/,
  )
  assert.throws(
    () => renderStaticHead('<head></head>', { title: '  ', description: 'x' }),
    /title 不能为空/,
  )
  // index.html 本身不得硬编码默认文案
  const source = read('index.html')
  assert.equal(source.includes(defaults.title), false, 'index.html 不应硬编码站点默认标题')
  assert.equal(source.includes(defaults.description), false, 'index.html 不应硬编码默认描述')
})

test('§S-STATICHEAD J1 注入值做 HTML 转义且三语默认值非空', () => {
  const escaped = renderStaticHead(
    '<head><title></title></head>',
    { title: 'A & "B" <C>', description: "x'y \"z\" & <w>" },
  )
  assert.equal(escaped.includes('<title>A &amp; &quot;B&quot; &lt;C&gt;</title>'), true)
  assert.equal(
    escaped.includes('<meta name="description" content="x\'y &quot;z&quot; &amp; &lt;w&gt;" />'),
    true,
  )

  for (const loc of ['zh-CN', 'zh-TW', 'en-US']) {
    const d = resolveStaticHeadDefaults(readJson(`src/i18n/locales/${loc}.json`))
    assert.ok(d.title.trim().length > 0, `${loc} siteName 为空`)
    assert.ok(d.description.trim().length > 0, `${loc} footer.description 为空`)
  }
})

test('§S-STATICHEAD J1 vite.config.ts 接入静态 head 插件（同源 zh-CN）', () => {
  const cfg = read('vite.config.ts')
  assert.equal(cfg.includes('staticHeadPlugin()'), true, 'vite.config.ts 未注册 staticHeadPlugin')
  assert.equal(cfg.includes("src/i18n/locales/zh-CN.json"), true, '静态 head 未读取 zh-CN locale')
  assert.equal(cfg.includes('renderStaticHead(html, defaults)'), true, 'transformIndexHtml 未调用 renderStaticHead')
})
