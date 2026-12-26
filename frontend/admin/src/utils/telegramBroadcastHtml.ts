import DOMPurify from 'dompurify'

// Telegram Bot API 的 parse_mode=HTML 只支持固定的一小撮标签
// （https://core.telegram.org/bots/api#html-style）：b/strong/i/em/u/ins/s/strike/del/
// a/code/pre/span(tg-spoiler)/blockquote/tg-spoiler/br。
// 后台广播详情页直接 v-html 渲染 broadcast.message_html，而这串内容虽由管理员录入，
// 仍可能经导入/上游/复制粘贴带入 <script>/<img onerror> 等，一旦执行就能读走
// localStorage 里的 admin_token。因此白名单只放行 Telegram 会接受的那组标签；
// <a href> 只放行 http(s)/tg/mailto/页内锚点，挡掉 javascript:/data: 等可执行协议。
export const TELEGRAM_BROADCAST_SANITIZE_CONFIG = {
  ALLOWED_TAGS: [
    'b', 'strong', 'i', 'em', 'u', 'ins', 's', 'strike', 'del',
    'a', 'code', 'pre', 'span', 'blockquote', 'tg-spoiler', 'br',
  ],
  ALLOWED_ATTR: ['href'],
  FORBID_ATTR: ['style', 'class', 'id'],
  ALLOW_DATA_ATTR: false,
  ALLOWED_URI_REGEXP: /^(?:https?:|tg:|mailto:|#)/i,
}

/**
 * 把广播 message_html 净化成可安全交给 v-html 的 HTML。
 *
 * 净化后再统一给外链补 target/rel：交给 DOMPurify 输出 DOM 片段而不是字符串，
 * 避免用正则改 HTML 时反而引入新的注入面。
 */
export function sanitizeTelegramBroadcastHtml(raw: string): string {
  if (!raw) return ''

  const fragment = DOMPurify.sanitize(raw, {
    ...TELEGRAM_BROADCAST_SANITIZE_CONFIG,
    RETURN_DOM_FRAGMENT: true,
  })
  // DOMPurify 3.5.x 起 RETURN_DOM_FRAGMENT 的返回类型是 DocumentFragment | null
  // （3.4.x 为 DocumentFragment）。极端情况下返回 null 时安全兜底为空串。
  if (!fragment) return ''
  fragment.querySelectorAll('a[href]').forEach((anchor) => {
    anchor.setAttribute('target', '_blank')
    anchor.setAttribute('rel', 'noopener noreferrer')
  })
  const holder = document.createElement('div')
  holder.appendChild(fragment)
  return holder.innerHTML
}
