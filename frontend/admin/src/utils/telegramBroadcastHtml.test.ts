import { describe, expect, it } from 'vitest'
import { sanitizeTelegramBroadcastHtml } from './telegramBroadcastHtml'

// 后台广播详情页把 broadcast.message_html 直接交给 v-html。message_html 虽由管理员
// 录入，仍可能经复制粘贴/导入带入恶意 HTML，执行后可读走 localStorage 里的 admin_token。
// 这批用例防回归：以后有人放宽白名单、换成裸 v-html 或升级 DOMPurify 行为变化时会红。
describe('sanitizeTelegramBroadcastHtml', () => {
  const attacks: Array<[name: string, payload: string]> = [
    ['script 标签', '<script>alert(1)</script>hello'],
    ['img onerror', '<img src=x onerror=alert(localStorage.admin_token)>'],
    ['a javascript:', '<a href="javascript:alert(1)">click</a>'],
    ['a 大小写混淆', '<a href="JaVaScRiPt:alert(1)">click</a>'],
    ['a 带前导空格', '<a href=" javascript:alert(1)">y</a>'],
    ['a data:text/html', '<a href="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">x</a>'],
    ['svg onload', '<svg onload=alert(1)></svg>'],
    ['iframe srcdoc', '<iframe srcdoc="<script>alert(1)</script>"></iframe>'],
    ['div onmouseover', '<div onmouseover="alert(1)">x</div>'],
    ['style 表达式', '<span style="background:url(javascript:alert(1))">x</span>'],
    ['form + formaction', '<form action=x><button formaction=javascript:alert(1)>x</button></form>'],
    ['object/embed', '<object data="javascript:alert(1)"></object><embed src="javascript:alert(1)">'],
    ['meta refresh', '<meta http-equiv="refresh" content="0;url=javascript:alert(1)">'],
    ['base 标签劫持', '<base href="https://evil.example/">'],
  ]

  const forbidden = [
    /\son\w+\s*=/i,
    /javascript:/i,
    /<script/i,
    /<iframe/i,
    /srcdoc/i,
    /formaction/i,
    /data:text\/html/i,
    /<object/i,
    /<embed/i,
    /<meta/i,
    /<base[\s>]/i,
    /\sstyle\s*=/i,
  ]

  it.each(attacks)('中和 %s', (_name, payload) => {
    const html = sanitizeTelegramBroadcastHtml(payload)
    for (const pattern of forbidden) {
      expect(html, `payload="${payload}" 输出="${html}"`).not.toMatch(pattern)
    }
  })

  it('保留 Telegram HTML 正常排版', () => {
    const html = sanitizeTelegramBroadcastHtml(
      '<b>加粗</b> <i>斜体</i> <u>下划线</u> <a href="https://t.me/demo">频道</a> <code>code</code> <pre>pre</pre>',
    )
    expect(html).toContain('<b>加粗</b>')
    expect(html).toContain('<i>斜体</i>')
    expect(html).toContain('<u>下划线</u>')
    expect(html).toContain('<code>code</code>')
    expect(html).toContain('<pre>pre</pre>')
    expect(html).toContain('href="https://t.me/demo"')
  })

  it('外链补 target/rel，tg:// 链接保留', () => {
    const html = sanitizeTelegramBroadcastHtml(
      '<a href="https://t.me/demo">a</a> <a href="tg://user?id=42">b</a>',
    )
    expect(html).toContain('target="_blank"')
    expect(html).toContain('rel="noopener noreferrer"')
    expect(html).toContain('href="tg://user?id=42"')
  })

  it('空串/空值返回空串', () => {
    expect(sanitizeTelegramBroadcastHtml('')).toBe('')
    expect(sanitizeTelegramBroadcastHtml(undefined as unknown as string)).toBe('')
  })
})
