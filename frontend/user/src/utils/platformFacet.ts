// §S-HOMEHERO H7：首页「平台」筛选维度的 slug 前缀映射（前端维度，不是 DB 类目）。
//
// 规则：按前缀匹配，最长前缀优先；未命中任何前缀返回 null（不归任何平台，「全部平台」下照常显示）。
// 平台值是固定品牌名，三语一致，因此直接作为显示文案（不经过 i18n 资源）。

export interface PlatformFacet {
  key: string
  label: string
  prefixes: string[]
}

export const PLATFORM_FACETS: PlatformFacet[] = [
  { key: 'github-copilot', label: 'GitHub Copilot', prefixes: ['github-copilot-'] },
  { key: 'chatgpt', label: 'ChatGPT', prefixes: ['chatgpt-'] },
  { key: 'claude', label: 'Claude', prefixes: ['claude-'] },
  { key: 'gemini', label: 'Gemini', prefixes: ['gemini-'] },
  { key: 'grok', label: 'Grok', prefixes: ['grok-'] },
  { key: 'suno', label: 'Suno', prefixes: ['suno-'] },
  { key: 'cursor', label: 'Cursor', prefixes: ['cursor-'] },
  { key: 'perplexity', label: 'Perplexity', prefixes: ['perplexity-'] },
  { key: 'midjourney', label: 'Midjourney', prefixes: ['midjourney-'] },
  { key: 'poe', label: 'Poe', prefixes: ['poe-'] },
  { key: 'notion', label: 'Notion', prefixes: ['notion-'] },
  { key: 'deepseek', label: 'DeepSeek', prefixes: ['deepseek-'] },
  { key: 'openai', label: 'OpenAI', prefixes: ['openai-', 'codex-'] },
]

/** 扁平化的前缀表，按前缀长度降序（最长前缀优先）。 */
export const PLATFORM_PREFIXES: Array<{ prefix: string; key: string }> = PLATFORM_FACETS
  .flatMap((facet) => facet.prefixes.map((prefix) => ({ prefix, key: facet.key })))
  .sort((a, b) => b.prefix.length - a.prefix.length)

const PLATFORM_KEY_SET = new Set(PLATFORM_FACETS.map((facet) => facet.key))

/** slug → 平台 key；未命中返回 null。 */
export const platformOfSlug = (slug: unknown): string | null => {
  if (typeof slug !== 'string') return null
  const normalized = slug.trim().toLowerCase()
  if (!normalized) return null
  for (const entry of PLATFORM_PREFIXES) {
    if (normalized.startsWith(entry.prefix)) return entry.key
  }
  return null
}

export const isPlatformKey = (value: unknown): value is string =>
  typeof value === 'string' && PLATFORM_KEY_SET.has(value)

export const platformLabel = (key: string): string =>
  PLATFORM_FACETS.find((facet) => facet.key === key)?.label ?? key
