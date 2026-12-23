/**
 * 站点品牌名兜底解析。
 *
 * 站点未配置 brand.site_name 时回落到中性兜底串（i18n common.siteName），
 * 不再使用上游项目的出厂品牌名，避免把别人的项目名当成本站品牌对外展示。
 */
export function resolveSiteName(raw: unknown, fallback: string): string {
  const text = typeof raw === 'string' ? raw.trim() : ''
  return text !== '' ? text : fallback
}
