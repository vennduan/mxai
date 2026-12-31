import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

import { resolveSiteName } from '../src/utils/siteName.ts'

// §S-BRANDCONTACT J1/J2：首页 hero 无 banner 时展示站点品牌（config.brand.site_name），
// 三语兜底文案不得再出现旧品牌名 MxAI；主站 contact 的 email / support_url 入口由 Footer 既有 v-if 消费。

const here = dirname(fileURLToPath(import.meta.url))
const root = join(here, '..')
const read = (rel: string) => readFileSync(join(root, rel), 'utf-8')
const LOCALES = ['zh-CN', 'zh-TW', 'en-US'] as const

test('§S-BRANDCONTACT J1 三语 locale 的 common.siteName 与 home.hero.title 不再含旧品牌 MxAI', () => {
  for (const locale of LOCALES) {
    const raw = read(`src/i18n/locales/${locale}.json`)
    assert.equal(raw.includes('MxAI'), false, `${locale}.json 仍残留 MxAI`)
    const messages = JSON.parse(raw)
    const siteName = messages.common.siteName as string
    const heroTitle = messages.home.hero.title as string
    assert.equal(typeof siteName, 'string')
    assert.notEqual(siteName.trim(), '', `${locale} common.siteName 兜底不能为空`)
    assert.equal(heroTitle, siteName, `${locale} hero 兜底标题应与站点名一致`)
  }
})

test('§S-BRANDCONTACT J2 hero 标题在无 banner / 无标题时走站点品牌解析', () => {
  const carousel = read('src/composables/useBannerCarousel.ts')
  assert.equal(carousel.includes("import { resolveSiteName } from '../utils/siteName'"), true)
  assert.equal(carousel.includes("import { useAppStore } from '../stores/app'"), true)
  assert.equal(carousel.includes('appStore.config?.brand?.site_name'), true)
  assert.equal(carousel.includes("resolveSiteName(appStore.config?.brand?.site_name, t('home.hero.title'))"), true)
  // heroTitle 的两个分支都走 fallbackHeroTitle（banner 有标题才覆盖）
  assert.match(
    carousel,
    /const heroTitle = computed\(\(\) => \{\s*if \(!heroBanner\.value\) return fallbackHeroTitle\.value\s*return getLocalizedText\(heroBanner\.value\.title\) \|\| fallbackHeroTitle\.value\s*\}\)/,
  )

  // 解析结果口径：配了站点品牌（现网 AISubs）返回品牌；未配回落中性兜底串（不再是 MxAI）
  const zh = JSON.parse(read('src/i18n/locales/zh-CN.json'))
  assert.equal(resolveSiteName('AISubs', zh.home.hero.title), 'AISubs')
  assert.equal(resolveSiteName('  AISubs  ', zh.common.siteName), 'AISubs')
  assert.equal(resolveSiteName('', zh.home.hero.title), zh.common.siteName)
  assert.equal(resolveSiteName('', zh.home.hero.title).includes('MxAI'), false)
})

test('§S-BRANDCONTACT J2 Footer 既有 email / support_url 入口仍在', () => {
  const footer = read('src/components/Footer.vue')
  assert.equal(footer.includes('v-if="config?.contact?.email"'), true)
  assert.equal(footer.includes('v-if="config?.contact?.support_url"'), true)
  assert.equal(footer.includes('`mailto:${config.contact.email}`'), true)
})
