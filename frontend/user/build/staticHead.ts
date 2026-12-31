import { readFileSync } from 'node:fs'

export interface StaticHeadDefaults {
  title: string
  description: string
}

/**
 * 静态 head 的默认文案口径（item 1169）：
 * 与运行时兜底同一份来源 —— 构建期读取默认语言包 zh-CN，不再另写一套字面量。
 * - title: common.siteName（与 main.ts 控制台横幅、resolveSiteName 兜底同一键）
 * - description: footer.description（页脚品牌描述，唯一已登记的站点级默认描述）
 */
export function resolveStaticHeadDefaults(messages: unknown): StaticHeadDefaults {
  const locale = messages as { common?: { siteName?: unknown }; footer?: { description?: unknown } } | null
  const title = String(locale?.common?.siteName ?? '').trim()
  const description = String(locale?.footer?.description ?? '').trim()
  if (!title) throw new Error('static head: 默认语言包缺少 common.siteName')
  if (!description) throw new Error('static head: 默认语言包缺少 footer.description')
  return { title, description }
}

/** 读取默认语言包（zh-CN）并解析静态 head 默认值。 */
export function loadStaticHeadDefaults(localeFile: string): StaticHeadDefaults {
  return resolveStaticHeadDefaults(JSON.parse(readFileSync(localeFile, 'utf-8')))
}

const escapeHtml = (raw: string): string =>
  raw
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')

/**
 * 向 index.html 注入静态 title + meta description（不跑 JS 即可被抓取）。
 *
 * canonical 结论 = B（不注入）：SPA 多路由共用一个 index.html，静态 canonical 会把
 * 商品/文章等子路由都指向首页；canonical 继续由运行时 usePageSeo 按当前路径写。
 * 若模板里意外出现 canonical，直接抛错防误伤。
 */
export function renderStaticHead(html: string, defaults: StaticHeadDefaults): string {
  const title = defaults.title.trim()
  const description = defaults.description.trim()
  if (!title) throw new Error('static head: title 不能为空')
  if (!description) throw new Error('static head: description 不能为空')
  if (/rel=["']canonical["']/i.test(html)) {
    throw new Error('static head: index.html 不得包含静态 canonical（会误伤子路由）')
  }
  if (/<meta[^>]*\bname=["']description["']/i.test(html)) {
    throw new Error('static head: index.html 已存在 meta description')
  }

  const titleTag = `<title>${escapeHtml(title)}</title>`
  const descriptionTag = `<meta name="description" content="${escapeHtml(description)}" />`

  let out: string
  if (/<title>\s*<\/title>/i.test(html)) {
    out = html.replace(/<title>\s*<\/title>/i, `${titleTag}\n  ${descriptionTag}`)
  } else if (/<title>/i.test(html)) {
    throw new Error('static head: index.html 已有非空 title，禁止另写第二套文案')
  } else if (/<\/head>/i.test(html)) {
    out = html.replace(/<\/head>/i, `  ${titleTag}\n  ${descriptionTag}\n</head>`)
  } else {
    throw new Error('static head: index.html 缺少 <head> 闭合标签')
  }
  return out
}
