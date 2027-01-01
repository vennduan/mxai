#!/usr/bin/env node
// cdp-probe.mjs -- 通用零依赖 CDP 探针：为 spec-check 的运行时判据提供「读数」，本身不判定。
//
// 不新增任何依赖：直接复用 measure-image-sizes.mjs 里同一套 Node 内置 WebSocket
// 驱动 Chrome DevTools Protocol 的做法（同源实现，见该脚本第 81 行起）。
//
// 职责边界（重要）：本探针只负责「打开页面 → 抓 Runtime/Network 事件 →
// Runtime.evaluate → Emulation.setDeviceMetricsOverride → 等待/重试」，把读数以
// JSON 打到 stdout；**是否 PASS/FAIL 一律留给 scripts/spec-check.sh 的判据函数**。
// 探针读数不足以判定时，判据函数只能 SKIP，不能猜。
//
// 安全边界：只打 127.0.0.1 / localhost 的本地实例（spec-check 只允许 127.0.0.1）。
//
// 用法（最简）：
//   node scripts/cdp-probe.mjs --url http://127.0.0.1:5173/
//   node scripts/cdp-probe.mjs --url http://127.0.0.1:5173/ --viewport 390x844 --mobile --dpr 2 \
//     --samples 2 --interval-ms 350 --sample-expr "document.querySelector('canvas[data-hero-scene]') && document.querySelector('canvas[data-hero-scene]').toDataURL()"
//   node scripts/cdp-probe.mjs --plan-file plan.json     # 复杂交互（点击/等待/连续采样/locqlStorage）
//
// plan JSON 结构（全部可选，缺省即只加载首页取快照）：
//   {
//     "url": "http://127.0.0.1:5174/definitely-not-a-route",
//     "viewport": {"width":390,"height":844,"deviceScaleFactor":2,"mobile":true},
//     "storage": {"token":"..."},          // localStorage 预置后 reload（后台已登录会话）
//     "settleMs": 2500,
//     "steps": [ {"eval":"..."}, {"click":"selector"}, {"waitMs":800}, {"waitFor":"selector"} ],
//     "samples": {"expr":"...", "count":2, "intervalMs":350},
//     "snapshot": true
//   }
//
// 退出码：0 = 拿到读数（不代表判据成立）；3 = 探针不可用（无 Chrome/Edge、启动失败等），
//         供 spec-check 判「读数不足 → SKIP」。

import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync, readFileSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const CHROME_CANDIDATES = [
  process.env.CHROME_PATH || '',
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  'C:/Program Files/Microsoft/Edge/Application/msedge.exe',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
]

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

function resolveChrome() {
  for (const c of CHROME_CANDIDATES) {
    if (c && existsSync(c)) return c
  }
  return ''
}

function parseArgs(argv) {
  const a = { url: '', viewport: '', mobile: false, dpr: 0, planFile: '', planJson: '', settleMs: 2500, samples: 0, intervalMs: 350, sampleExpr: '', snapshot: false }
  for (let i = 2; i < argv.length; i++) {
    const k = argv[i]
    if (!k.startsWith('--')) continue
    const name = k.slice(2)
    const val = argv[i + 1] && !argv[i + 1].startsWith('--') ? argv[++i] : ''
    if (name === 'url') a.url = val
    else if (name === 'viewport') a.viewport = val
    else if (name === 'dpr') a.dpr = Number(val)
    else if (name === 'mobile') a.mobile = true
    else if (name === 'plan-file') a.planFile = val
    else if (name === 'plan-json') a.planJson = val
    else if (name === 'settle-ms') a.settleMs = Number(val)
    else if (name === 'samples') a.samples = Number(val)
    else if (name === 'interval-ms') a.intervalMs = Number(val)
    else if (name === 'sample-expr') a.sampleExpr = val
    else if (name === 'snapshot') a.snapshot = true
  }
  return a
}

function buildPlan(args) {
  let plan = {}
  if (args.planFile) plan = JSON.parse(readFileSync(args.planFile, 'utf8'))
  else if (args.planJson) plan = JSON.parse(args.planJson)
  if (args.url) plan.url = args.url
  if (!plan.url) throw new Error('缺少 --url 或 plan.url')
  if (args.viewport) {
    const [w, h] = args.viewport.split('x').map(Number)
    plan.viewport = { width: w, height: h, deviceScaleFactor: args.dpr || 1, mobile: args.mobile }
  } else if (args.dpr && plan.viewport) {
    plan.viewport.deviceScaleFactor = args.dpr
  }
  if (args.samples > 0 && args.sampleExpr) plan.samples = { expr: args.sampleExpr, count: args.samples, intervalMs: args.intervalMs }
  if (args.snapshot) plan.snapshot = true
  if (plan.settleMs == null) plan.settleMs = args.settleMs
  return plan
}

// CDP 客户端：一条 WebSocket 承载全部命令与事件（与 measure-image-sizes.mjs 同一实现）。
class CDP {
  constructor(socket) {
    this.socket = socket
    this.nextId = 1
    this.pending = new Map()
    this.listeners = new Map()
    socket.addEventListener('message', (event) => {
      const message = JSON.parse(event.data)
      if (message.id && this.pending.has(message.id)) {
        const { resolve, reject } = this.pending.get(message.id)
        this.pending.delete(message.id)
        if (message.error) reject(new Error(`${message.error.message} (${JSON.stringify(message.error.data ?? '')})`))
        else resolve(message.result)
        return
      }
      if (message.method) {
        for (const listener of this.listeners.get(message.method) ?? []) listener(message.params, message.sessionId)
      }
    })
  }
  on(method, listener) {
    const list = this.listeners.get(method) ?? []
    list.push(listener)
    this.listeners.set(method, list)
  }
  send(method, params = {}, sessionId) {
    const id = this.nextId++
    const payload = { id, method, params }
    if (sessionId) payload.sessionId = sessionId
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject })
      this.socket.send(JSON.stringify(payload))
    })
  }
}

async function launch(chromePath, viewport) {
  const userDataDir = mkdtempSync(join(tmpdir(), 'cdp-probe-'))
  const w = viewport?.width || 1280
  const h = viewport?.height || 900
  const child = spawn(
    chromePath,
    [
      '--headless=new',
      '--disable-gpu',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-extensions',
      '--disable-background-networking',
      `--user-data-dir=${userDataDir}`,
      '--remote-debugging-port=0',
      `--window-size=${w},${h}`,
      'about:blank',
    ],
    { stdio: ['ignore', 'ignore', 'ignore'] },
  )
  const portFile = join(userDataDir, 'DevToolsActivePort')
  let port = null
  for (let i = 0; i < 100; i++) {
    if (existsSync(portFile)) {
      const content = readFileSync(portFile, 'utf8').split('\n')
      if (content[0]) { port = Number(content[0]); break }
    }
    await sleep(100)
  }
  if (!port) { child.kill(); throw new Error('Chrome 启动失败：拿不到调试端口') }
  const version = await (await fetch(`http://127.0.0.1:${port}/json/version`)).json()
  const socket = new WebSocket(version.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true })
    socket.addEventListener('error', reject, { once: true })
  })
  return {
    cdp: new CDP(socket),
    async close() {
      try { socket.close() } catch {}
      child.kill()
      await sleep(300)
      try { rmSync(userDataDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 150 }) } catch {}
    },
  }
}

const SNAPSHOT_EXPR = `(() => {
  const d = document.documentElement;
  return {
    title: document.title,
    bodyText: (document.body && document.body.innerText || '').slice(0, 2000),
    scrollWidth: d.scrollWidth,
    innerWidth: window.innerWidth,
    scrollHeight: d.scrollHeight,
    innerHeight: window.innerHeight,
  };
})()`

async function run(plan) {
  const chrome = resolveChrome()
  if (!chrome) {
    const err = new Error('未找到 Chrome/Edge，请设 CHROME_PATH 或安装 Chrome/Edge')
    err.probeUnavailable = true
    throw err
  }
  const { cdp, close } = await launch(chrome, plan.viewport)
  const out = { probe_ok: false, url: plan.url, title: '', exceptions: [], consoleErrors: [], network: [], steps: [], samples: [], snapshot: null }
  const requests = new Map()
  try {
    const { targetId } = await cdp.send('Target.createTarget', { url: 'about:blank' })
    const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: true })
    await cdp.send('Runtime.enable', {}, sessionId)
    await cdp.send('Network.enable', {}, sessionId)
    await cdp.send('Page.enable', {}, sessionId)

    cdp.on('Runtime.exceptionThrown', (p, s) => {
      if (s !== sessionId) return
      const ex = p.exceptionDetails || {}
      const text = (ex.exception && (ex.exception.description || ex.exception.value)) || ex.text || 'exceptionThrown'
      out.exceptions.push(String(text).slice(0, 500))
    })
    cdp.on('Runtime.consoleAPICalled', (p, s) => {
      if (s !== sessionId || p.type !== 'error') return
      const text = (p.args || []).map((a) => (a.value != null ? a.value : a.description || a.type)).join(' ')
      out.consoleErrors.push(String(text).slice(0, 500))
    })
    cdp.on('Network.requestWillBeSent', (p, s) => {
      if (s !== sessionId) return
      requests.set(p.requestId, { method: p.request.method, url: p.request.url, status: null, type: p.type })
    })
    cdp.on('Network.responseReceived', (p, s) => {
      if (s !== sessionId) return
      const r = requests.get(p.requestId)
      if (r) { r.status = p.response.status; r.type = p.type }
    })

    if (plan.viewport) {
      await cdp.send('Emulation.setDeviceMetricsOverride', {
        width: plan.viewport.width,
        height: plan.viewport.height,
        deviceScaleFactor: plan.viewport.deviceScaleFactor || 1,
        mobile: !!plan.viewport.mobile,
      }, sessionId)
    }

    // localStorage 预置：必须在目标页首次导航「之前」完成，否则前端鉴权守卫已
    // 先把未登录访问重定向到 /login，再 reload 就落到首页而不是目标路由。
    // 先到同源根建立存储作用域 → 写入 → 再导航到目标 URL。
    if (plan.storage && typeof plan.storage === 'object') {
      const origin = new URL(plan.url).origin + '/'
      await cdp.send('Page.navigate', { url: origin }, sessionId)
      await sleep(1200)
      const kv = JSON.stringify(plan.storage)
      await cdp.send('Runtime.evaluate', { expression: `(() => { const o=${kv}; for (const k in o) localStorage.setItem(k, o[k]); return true; })()`, returnByValue: true }, sessionId)
      await cdp.send('Page.navigate', { url: plan.url }, sessionId)
      await sleep(plan.settleMs || 2500)
    } else {
      await cdp.send('Page.navigate', { url: plan.url }, sessionId)
      await sleep(plan.settleMs || 2500)
    }

    const evalExpr = async (expr) => {
      const res = await cdp.send('Runtime.evaluate', { expression: expr, returnByValue: true, awaitPromise: true }, sessionId)
      if (res.exceptionDetails) {
        const ex = res.exceptionDetails
        return { ok: false, error: (ex.exception && ex.exception.description) || ex.text }
      }
      return { ok: true, value: res.result ? res.result.value : undefined }
    }

    for (const step of plan.steps || []) {
      if (step.waitMs != null) { await sleep(step.waitMs); out.steps.push({ waitMs: step.waitMs, ok: true }); continue }
      if (step.waitFor) {
        let found = false
        for (let i = 0; i < 40; i++) {
          const r = await evalExpr(`!!document.querySelector(${JSON.stringify(step.waitFor)})`)
          if (r.ok && r.value) { found = true; break }
          await sleep(150)
        }
        out.steps.push({ waitFor: step.waitFor, ok: found })
        continue
      }
      if (step.click) {
        const r = await evalExpr(`(() => { const el=document.querySelector(${JSON.stringify(step.click)}); if(!el) return {ok:false,error:'selector not found'}; el.click(); return {ok:true}; })()`)
        out.steps.push({ click: step.click, ...(r.value || { ok: r.ok, error: r.error }) })
        continue
      }
      if (step.eval) {
        const r = await evalExpr(step.eval)
        out.steps.push({ eval: step.eval.slice(0, 120), ok: r.ok, value: r.value, error: r.error })
        continue
      }
    }

    if (plan.samples && plan.samples.expr) {
      const n = plan.samples.count || 2
      for (let i = 0; i < n; i++) {
        const r = await evalExpr(plan.samples.expr)
        out.samples.push(r.ok ? r.value : { __error: r.error })
        if (i < n - 1) await sleep(plan.samples.intervalMs || 350)
      }
    }

    if (plan.snapshot !== false) {
      const r = await evalExpr(SNAPSHOT_EXPR)
      out.snapshot = r.ok ? r.value : { error: r.error }
    }
    out.title = out.snapshot && out.snapshot.title ? out.snapshot.title : ''
    out.network = Array.from(requests.values()).map((r) => ({ method: r.method, url: r.url, status: r.status, type: r.type }))
    out.probe_ok = true
  } finally {
    await close()
  }
  return out
}

function emit(obj) {
  process.stdout.write(JSON.stringify(obj) + '\n')
}

const args = parseArgs(process.argv)
let plan
try {
  plan = buildPlan(args)
} catch (e) {
  emit({ probe_ok: false, error: String(e.message) })
  process.exit(3)
}
try {
  const out = await run(plan)
  emit(out)
  process.exit(0)
} catch (e) {
  emit({ probe_ok: false, error: String(e.message), unavailable: !!e.probeUnavailable })
  process.exit(3)
}
