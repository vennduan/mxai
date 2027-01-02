#!/usr/bin/env node
// seed-local-stack.mjs -- 为本地 mxai 实例按 docs/spec 各节「验证环境」播种测试数据。
//
// 职责边界：本脚本只负责「对 127.0.0.1 的本地实例做一次可重复的 HTTP 播种」，
// 本身不做任何 PASS/FAIL 判定（判定在 scripts/spec-check.sh）。零依赖：只用 Node
// 内置 fetch / crypto，复用 Vite/Node 运行时（与 scripts/cdp-probe.mjs 同风格）。
//
// 播种内容（足够覆盖 §S-HOMEHERO J3.runtime/J5、§S-STOREFRONT J2.4/J6/J4.3、
// §S-ADMINPAGES J0.1/J1.3、§S-ADMINVALIDATE J4、§S-ADMIN404 J3、§S-ERRMSG J3 等）：
//   - 超管 admin + 强制绑定 TOTP（拿到已绑定会话 token，供后台/CDP 判据用）；
//   - 3 个一级分类 + 17 个商品（覆盖 14 个平台 slug 前缀，热门商品≥5）；
//   - 自动交付（auto）商品 + 卡密库存（§S-STOREFRONT J4.3 订单超时取消后卡密释放）；
//   - 订单超时配置 order_config.payment_expire_minutes=1（J4.3 按可配置项等一个过期窗口）；
//   - 可支付支付渠道（wallet 余额通道 + 假 epay 渠道 gateway_url=http://127.0.0.1:9）；
//   - 一个测试用户账号。
//
// 安全边界：只允许 http://127.0.0.1 / http://localhost，绝不连生产。
//
// 用法：
//   node scripts/seed-local-stack.mjs [--base http://127.0.0.1:8080] [--state-file <path>]
// 退出码：0 = 播种成功；1 = 播种失败；2 = 用法/安全边界错误。

import { createHmac } from 'node:crypto'
import { readFileSync, writeFileSync, existsSync } from 'node:fs'

const ADMIN_USER = process.env.DJ_DEFAULT_ADMIN_USERNAME || 'admin'
const ADMIN_PASS = process.env.DJ_DEFAULT_ADMIN_PASSWORD || 'Admin12345!'
const TEST_USER_EMAIL = 'test-user@local.test'
const TEST_USER_PASS = 'User12345!'

function parseArgs(argv) {
  const a = { base: process.env.SPEC_BACKEND || 'http://127.0.0.1:8080', stateFile: '' }
  for (let i = 2; i < argv.length; i++) {
    const k = argv[i]
    const v = argv[i + 1]
    if (k === '--base') { a.base = v; i++ }
    else if (k === '--state-file') { a.stateFile = v; i++ }
    else if (k === '-h' || k === '--help') {
      console.log('usage: node scripts/seed-local-stack.mjs [--base http://127.0.0.1:8080] [--state-file <path>]')
      process.exit(0)
    } else { console.error(`unknown arg: ${k}`); process.exit(2) }
  }
  a.base = a.base.replace(/\/+$/, '')
  return a
}

// 只允许本机回环地址：任何非 127.0.0.1/localhost 的 base 一律拒绝（绝不连生产）。
function assertLocal(base) {
  let u
  try { u = new URL(base) } catch { throw new Error(`非法 base：${base}`) }
  const host = u.hostname
  if (!['127.0.0.1', 'localhost', '::1'].includes(host)) {
    throw new Error(`安全边界：只允许 127.0.0.1/localhost，拒绝 ${host}`)
  }
}

function log(msg) { process.stderr.write(`[seed] ${msg}\n`) }

async function api(base, method, path, { body, token } = {}) {
  const headers = { 'X-Lang': 'zh-CN' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers['Authorization'] = `Bearer ${token}`
  const res = await fetch(base + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  let json
  try { json = JSON.parse(text) } catch { json = { status_code: -1, msg: text } }
  return { http: res.status, ...json }
}

// TOTP（RFC 6238，SHA1 / 6 位 / 30s），与后台 2FA 验证器一致。
function totp(secret) {
  const clean = (secret || '').toUpperCase().replace(/=+$/, '')
  const key = base32Decode(clean)
  const counter = Math.floor(Date.now() / 1000 / 30)
  const buf = Buffer.alloc(8)
  buf.writeUInt32BE(Math.floor(counter / 0x100000000), 0)
  buf.writeUInt32BE(counter >>> 0, 4)
  const hmac = createHmac('sha1', key).update(buf).digest()
  const offset = hmac[hmac.length - 1] & 0x0f
  const code = ((hmac.readUInt32BE(offset) & 0x7fffffff) % 1000000).toString().padStart(6, '0')
  return code
}

function base32Decode(input) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0, value = 0
  const out = []
  for (const ch of input) {
    const idx = alphabet.indexOf(ch)
    if (idx === -1) continue
    value = (value << 5) | idx
    bits += 5
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff)
      bits -= 8
    }
  }
  return Buffer.from(out)
}

// 取得一个「已绑定 TOTP 的超管会话 token」，并对未绑定超管完成一次性绑定。
async function ensureAdminToken(base, state) {
  const first = await api(base, 'POST', '/api/v1/admin/login', {
    body: { username: ADMIN_USER, password: ADMIN_PASS },
  })
  if (first.status_code !== 0) {
    throw new Error(`超管登录失败：${first.msg || JSON.stringify(first)}`)
  }
  const d = first.data || {}
  if (d.requires_totp) {
    // 已绑定 TOTP：需要动态码完成挑战。secret 必须来自本次 up 的 state 文件。
    if (!state.totp_secret) throw new Error('超管已绑定 TOTP 但缺少 state 中的 secret（请先 down 重建一次性库）')
    const code = totp(state.totp_secret)
    const verify = await api(base, 'POST', '/api/v1/admin/login/verify-2fa', {
      body: { challenge_token: d.challenge_token, code },
    })
    if (verify.status_code !== 0 || !verify.data || !verify.data.token) {
      throw new Error(`2FA 挑战验证失败：${verify.msg || JSON.stringify(verify)}`)
    }
    return verify.data.token
  }
  // 未绑定：先用登录 token 绑定 TOTP。
  const token = d.token
  if (!token) throw new Error('登录响应无 token')
  const status = await api(base, 'GET', '/api/v1/admin/2fa/status', { token })
  if (status.status_code === 0 && status.data && status.data.enabled) {
    // 已绑定却没要求 TOTP（异常），仍用当前 token 继续。
    return token
  }
  const setup = await api(base, 'POST', '/api/v1/admin/2fa/setup', { token })
  if (setup.status_code !== 0 || !setup.data || !setup.data.secret) {
    throw new Error(`2FA setup 失败：${setup.msg || JSON.stringify(setup)}`)
  }
  const secret = setup.data.secret
  const code = totp(secret)
  const enable = await api(base, 'POST', '/api/v1/admin/2fa/enable', { token, body: { code } })
  if (enable.status_code !== 0) {
    throw new Error(`2FA enable 失败：${enable.msg || JSON.stringify(enable)}`)
  }
  state.totp_secret = secret
  state.recovery_codes = (enable.data && enable.data.recovery_codes) || []
  log(`超管 TOTP 已绑定（recovery codes=${state.recovery_codes.length}）`)
  return token
}

// 确认超管合规声明（支付/财务类接口的前置；仅超管可调用）。
async function ensureCompliance(base, token) {
  const status = await api(base, 'GET', '/api/v1/admin/compliance/status', { token })
  if (status.status_code === 0 && status.data && status.data.acknowledged) return 'already'
  const ack = await api(base, 'POST', '/api/v1/admin/compliance/acknowledge', {
    token,
    body: {
      segment1: '我已阅读并理解上述合规声明提醒',
      segment2: '知悉相关法律风险',
      segment3: '并确认自行承担部署运营和收费行为产生的法律责任',
    },
  })
  if (ack.status_code !== 0) throw new Error(`合规声明确认失败：${ack.msg || JSON.stringify(ack)}`)
  return ack.data && ack.data.already_acknowledged ? 'already' : 'acknowledged'
}

const CATEGORIES = [
  { slug: 'ai-topup', name: { 'zh-CN': 'AI 充值', 'zh-TW': 'AI 儲值', 'en-US': 'AI Top-up' }, icon: 'bolt', sort_order: 1 },
  { slug: 'ai-accounts', name: { 'zh-CN': 'AI 账号', 'zh-TW': 'AI 帳號', 'en-US': 'AI Accounts' }, icon: 'user', sort_order: 2 },
  { slug: 'api-credit', name: { 'zh-CN': 'API 额度', 'zh-TW': 'API 額度', 'en-US': 'API Credit' }, icon: 'code', sort_order: 3 },
]

// slug 前缀覆盖 §S-HOMEHERO H7 的全部 14 个平台映射，且每个一级分类都有商品。
const PRODUCTS = [
  { slug: 'chatgpt-plus-sub', cat: 'ai-accounts', price: 199, title: 'ChatGPT Plus 订阅' },
  { slug: 'chatgpt-team-account', cat: 'ai-accounts', price: 399, title: 'ChatGPT Team 账号' },
  { slug: 'claude-pro-sub', cat: 'ai-accounts', price: 219, title: 'Claude Pro 订阅' },
  { slug: 'claude-max5x-account', cat: 'ai-accounts', price: 599, title: 'Claude Max 5x 账号' },
  { slug: 'gemini-basic-account', cat: 'ai-accounts', price: 129, title: 'Gemini 基础账号' },
  { slug: 'grok-account', cat: 'ai-accounts', price: 99, title: 'Grok 账号' },
  { slug: 'notion-business-account', cat: 'ai-accounts', price: 189, title: 'Notion 商业账号' },
  { slug: 'suno-sub', cat: 'ai-topup', price: 89, title: 'Suno 订阅' },
  { slug: 'cursor-pro-sub', cat: 'ai-topup', price: 149, title: 'Cursor Pro 订阅' },
  { slug: 'poe-sub', cat: 'ai-topup', price: 79, title: 'Poe 订阅' },
  { slug: 'perplexity-pro-sub', cat: 'ai-topup', price: 119, title: 'Perplexity Pro 订阅' },
  { slug: 'midjourney-sub', cat: 'ai-topup', price: 139, title: 'Midjourney 订阅' },
  { slug: 'github-copilot-sub', cat: 'ai-topup', price: 69, title: 'GitHub Copilot 订阅' },
  { slug: 'deepseek-api-50', cat: 'api-credit', price: 50, title: 'DeepSeek API 50 额度' },
  { slug: 'openai-api-20', cat: 'api-credit', price: 20, title: 'OpenAI API 20 额度' },
  { slug: 'codex-credit', cat: 'api-credit', price: 30, title: 'Codex 额度' },
  // 游客可购商品（§S-STOREFRONT J3.6 游客结算需 purchase_type=guest 的商品；
  // 其余 member 商品会员可购、游客被「仅限会员购买」拒绝）。slug 不命中平台前缀，平台筛选下不单列。
  { slug: 'guest-trial-pack', cat: 'ai-topup', price: 9, title: '游客体验包', guest: true },
  // 自动交付卡密商品（§S-STOREFRONT J4.3 订单超时取消后卡密释放：auto 交付 + 卡密库存，
  // seed 会为其导入卡密；member 测试用户下单即占用卡密、超时取消后释放回 available）。
  { slug: 'auto-card-demo', cat: 'ai-topup', price: 12, title: '自动发货卡密体验', auto: true },
]

async function ensureCategories(base, token) {
  const res = await api(base, 'GET', '/api/v1/admin/categories', { token })
  const existing = (res.data && (res.data.data || res.data)) || []
  const list = Array.isArray(existing) ? existing : []
  const bySlug = new Map(list.map((c) => [c.slug, c]))
  const ids = {}
  for (const c of CATEGORIES) {
    let hit = bySlug.get(c.slug)
    if (!hit) {
      const created = await api(base, 'POST', '/api/v1/admin/categories', {
        token,
        body: { parent_id: 0, slug: c.slug, name: c.name, icon: c.icon, sort_order: c.sort_order },
      })
      if (created.status_code !== 0) throw new Error(`创建分类 ${c.slug} 失败：${created.msg}`)
      hit = created.data || {}
    }
    ids[c.slug] = hit.id
  }
  return ids
}

async function ensureProducts(base, token, catIds) {
  const res = await api(base, 'GET', '/api/v1/admin/products?page=1&page_size=200', { token })
  const list = (res.data && (res.data.data || res.data)) || []
  const arr = Array.isArray(list) ? list : []
  const bySlug = new Map(arr.map((p) => [p.slug, p]))
  const ids = {}
  let created = 0
  for (const p of PRODUCTS) {
    const hit = bySlug.get(p.slug)
    if (hit) { ids[p.slug] = hit.id; continue }
    const body = {
      category_id: catIds[p.cat],
      slug: p.slug,
      title: { 'zh-CN': p.title, 'zh-TW': p.title, 'en-US': p.title },
      description: { 'zh-CN': `${p.title}（本地测试数据）`, 'zh-TW': `${p.title}（本地測試資料）`, 'en-US': `${p.title} (local test data)` },
      price_amount: p.price,
      purchase_type: p.guest ? 'guest' : 'member',
      fulfillment_type: p.auto ? 'auto' : 'manual',
      stock_display_mode: 'exact',
      is_active: true,
      sort_order: 0,
      tags: ['local-test'],
    }
    if (!p.auto) body.manual_stock_total = 100
    const r = await api(base, 'POST', '/api/v1/admin/products', { token, body })
    if (r.status_code !== 0) throw new Error(`创建商品 ${p.slug} 失败：${r.msg}`)
    ids[p.slug] = (r.data && r.data.id) || 0
    created++
  }
  return { created, ids }
}

// 为 auto 交付商品补卡密库存（§S-STOREFRONT J4.3）：已有卡密则幂等跳过，
// 否则导入 5 条可用卡密并记下 product/sku id 供判据驱单。
async function ensureAutoCardSecrets(base, token, productId, slug) {
  if (!productId) throw new Error(`auto 商品 ${slug} 缺少 id`)
  const detail = await api(base, 'GET', `/api/v1/public/products/${slug}`)
  const pd = (detail && detail.data) || {}
  const sku = (pd.skus || [])[0] || {}
  const skuId = sku.id || 0
  const listRes = await api(base, 'GET', `/api/v1/admin/card-secrets?page=1&page_size=500&product_id=${productId}`, { token })
  if (listRes.status_code !== 0) throw new Error(`读取卡密列表失败：${listRes.msg || JSON.stringify(listRes)}`)
  const rows = Array.isArray(listRes.data) ? listRes.data : ((listRes.data && listRes.data.data) || [])
  const existing = rows.filter((r) => String(r.product_id) === String(productId))
  if (existing.length > 0) {
    const available = existing.filter((r) => r.status === 'available').length
    return { product_id: productId, slug, sku_id: skuId, total: existing.length, available, imported: 0 }
  }
  const secrets = Array.from({ length: 5 }, (_, i) => `LOCAL-AUTO-${productId}-${String(i + 1).padStart(2, '0')}`)
  const imp = await api(base, 'POST', '/api/v1/admin/card-secrets/batch', {
    token,
    body: {
      product_id: productId,
      sku_id: skuId || undefined,
      secrets,
      batch_no: 'local-seed-auto',
      note: 'local stack seed for S-STOREFRONT J4.3',
      deduplicate: true,
    },
  })
  if (imp.status_code !== 0) throw new Error(`导入卡密失败：${imp.msg || JSON.stringify(imp)}`)
  const created = (imp.data && imp.data.created) || 0
  return { product_id: productId, slug, sku_id: skuId, total: created, available: created, imported: created }
}

// 订单超时窗口（可配置项 order_config.payment_expire_minutes）设为最小值 1 分钟，
// 让 §S-STOREFRONT J4.3 能在合理时间内等到 worker 超时取消；其余项保持原值/默认。
async function ensureOrderExpireConfig(base, token) {
  const cur = await api(base, 'GET', '/api/v1/admin/settings?key=order_config', { token })
  const data = (cur && cur.data) || {}
  if (Number(data.payment_expire_minutes) === 1) return 1
  const next = {
    payment_expire_minutes: 1,
    max_refund_days: Number(data.max_refund_days) > 0 ? Number(data.max_refund_days) : 30,
  }
  const upd = await api(base, 'PUT', '/api/v1/admin/settings', { token, body: { key: 'order_config', value: next } })
  if (upd.status_code !== 0) {
    log(`设置 order_config 失败（保留默认 ${data.payment_expire_minutes || '?'} 分钟）：${upd.msg || JSON.stringify(upd)}`)
    return Number(data.payment_expire_minutes) || 0
  }
  return 1
}

async function ensurePaymentChannels(base, token) {
  const res = await api(base, 'GET', '/api/v1/admin/payment-channels?page=1&page_size=200', { token })
  const list = (res.data && (res.data.data || res.data)) || []
  const arr = Array.isArray(list) ? list : []
  const existing = new Set(arr.map((c) => c.name))
  const wanted = [
    {
      name: '余额支付',
      provider_type: 'wallet',
      channel_type: 'wallet',
      interaction_mode: 'redirect',
      is_active: true,
      sort_order: 1,
    },
    {
      name: '测试易支付',
      provider_type: 'epay',
      channel_type: 'alipay',
      interaction_mode: 'redirect',
      is_active: true,
      sort_order: 2,
      config_json: {
        gateway_url: 'http://127.0.0.1:9',
        merchant_id: 'local-test',
        merchant_key: 'local-test-key',
        notify_url: `${base}/api/v1/payment/epay/notify`,
        return_url: `${base}/pay`,
      },
    },
  ]
  let created = 0
  for (const w of wanted) {
    if (existing.has(w.name)) continue
    const r = await api(base, 'POST', '/api/v1/admin/payment-channels', { token, body: w })
    if (r.status_code !== 0) throw new Error(`创建支付渠道 ${w.name} 失败：${r.msg}`)
    created++
  }
  return created
}

async function ensureTestUser(base) {
  const reg = await api(base, 'POST', '/api/v1/auth/register', {
    body: { email: TEST_USER_EMAIL, password: TEST_USER_PASS, agreement_accepted: true },
  })
  if (reg.status_code === 0) {
    const token = (reg.data && reg.data.token) || ''
    if (token) return { result: 'created', token }
  }
  // 已存在：登录确认可用并取 token（供 §S-STOREFRONT J3.5 会员结算免现登）。
  const login = await api(base, 'POST', '/api/v1/auth/login', {
    body: { email: TEST_USER_EMAIL, password: TEST_USER_PASS },
  })
  if (login.status_code === 0) {
    return { result: 'exists', token: (login.data && login.data.token) || '' }
  }
  return { result: `skip(${login.msg || reg.msg || 'unknown'})`, token: '' }
}

async function main() {
  const args = parseArgs(process.argv)
  try { assertLocal(args.base) } catch (e) { console.error(e.message); process.exit(2) }

  let state = {}
  if (args.stateFile && existsSync(args.stateFile)) {
    try { state = JSON.parse(readFileSync(args.stateFile, 'utf8')) } catch { state = {} }
  }

  const health = await api(args.base, 'GET', '/health').catch(() => null)
  if (!health || health.http !== 200) {
    console.error(`后端不可达：${args.base}/health（请先 up）`)
    process.exit(1)
  }

  log(`base=${args.base}`)
  const token = await ensureAdminToken(args.base, state)
  state.admin_user = ADMIN_USER
  state.admin_token = token
  if (args.stateFile) writeFileSync(args.stateFile, JSON.stringify(state, null, 2))

  const compliance = await ensureCompliance(args.base, token)
  const catIds = await ensureCategories(args.base, token)
  const prodRes = await ensureProducts(args.base, token, catIds)
  const prodCreated = prodRes.created
  const autoSlug = 'auto-card-demo'
  const autoSecrets = await ensureAutoCardSecrets(args.base, token, prodRes.ids[autoSlug], autoSlug)
  const orderExpireMinutes = await ensureOrderExpireConfig(args.base, token)
  const chanCreated = await ensurePaymentChannels(args.base, token)
  const userResult = await ensureTestUser(args.base)
  if (userResult.token) {
    state.test_user_email = TEST_USER_EMAIL
    state.test_user_password = TEST_USER_PASS
    state.test_user_token = userResult.token
  }

  state.auto_product_id = autoSecrets.product_id
  state.auto_product_slug = autoSlug
  state.auto_sku_id = autoSecrets.sku_id
  state.card_secrets_total = autoSecrets.total
  state.order_payment_expire_minutes = orderExpireMinutes
  if (args.stateFile) writeFileSync(args.stateFile, JSON.stringify(state, null, 2))

  // 汇总读数：供 scripts/spec-check.sh 的 status 子命令与人工核对用。
  const total = await api(args.base, 'GET', '/api/v1/public/products?page=1&page_size=1').catch(() => null)
  const publicTotal = total && total.pagination ? total.pagination.total : null
  const categoriesPublic = await api(args.base, 'GET', '/api/v1/public/categories').catch(() => null)
  const catCount = categoriesPublic && Array.isArray(categoriesPublic.data) ? categoriesPublic.data.length : null

  const summary = {
    admin_user: ADMIN_USER,
    admin_token_set: !!token,
    totp_bound: !!state.totp_secret,
    categories: Object.keys(catIds).length,
    categories_public: catCount,
    compliance,
    products_created: prodCreated,
    products_public_total: publicTotal,
    auto_product: { slug: autoSlug, id: autoSecrets.product_id, sku_id: autoSecrets.sku_id, card_secrets_total: autoSecrets.total, card_secrets_available: autoSecrets.available, card_secrets_imported: autoSecrets.imported },
    order_payment_expire_minutes: orderExpireMinutes,
    payment_channels_created: chanCreated,
    test_user: TEST_USER_EMAIL,
    test_user_result: userResult.result,
    test_user_token_set: !!userResult.token,
  }
  console.log(JSON.stringify(summary, null, 2))
}

main().catch((e) => { console.error(`[seed] 失败：${e.message}`); process.exit(1) })
