#!/usr/bin/env node
// cdp-probe.mjs -- 通用零依赖 CDP 探针：为 spec-check 的运行时判据提供「读数」，本身不判定。
//
// 不新增任何依赖：直接复用 measure-image-sizes.mjs 里同一套 Node 内置 WebSocket
// 驱动 Chrome DevTools Protocol 的做法（同源实现，见该脚本第 81 行起）。
//
// 职责边界（重要）：本探针只负责「打开页面 → 抓 Runtime/Network 事件 →
// Runtime.evaluate → Emulation.setDeviceMetricsOverride → 步骤序列（导航/点击/填值/
// 等待/拦截）→ 把读数以 JSON 打到 stdout」；**是否 PASS/FAIL 一律留给
// scripts/spec-check.sh 的判据函数**。探针读数不足以判定时，判据函数只能 SKIP，不能猜。
//
// 安全边界：只打 127.0.0.1 / localhost 的本地实例（spec-check 只允许 127.0.0.1）。
//
// 用法（最简，向后兼容 #183）：
//   node scripts/cdp-probe.mjs --url http://127.0.0.1:5173/
//   node scripts/cdp-probe.mjs --url http://127.0.0.1:5173/ --viewport 390x844 --mobile --dpr 2 \
//     --samples 2 --interval-ms 350 --sample-expr "document.title"
//   node scripts/cdp-probe.mjs --plan-file plan.json     # 复杂交互（点击/等待/连续采样/localStorage）
//
// plan JSON 结构（全部可选，缺省即只加载首页取快照）：
//   {
//     "url": "http://127.0.0.1:5174/definitely-not-a-route",
//     "viewport": {"width":390,"height":844,"deviceScaleFactor":2,"mobile":true},
//     "storage": {"token":"..."},          // localStorage 预置后 reload（后台已登录会话）
//     "settleMs": 2500,
//     "intercept": [                        // 可选：请求拦截（CDP Fetch）
//       {"urlContains":"/api/v1/public/products","method":"GET","action":"fail"},
//       {"urlContains":"/api/v1/public/products","action":{"status":200,"body":"{\"data\":[]}"}}
//     ],
//     "steps": [
//       {"goto":"http://127.0.0.1:5173/"},              // 同标签内导航
//       {"waitFor":"selector"},                          // 等选择器出现
//       {"fill":{"selector":"input[type=email]","value":"a@b.c"}},  // 填值 + 派发 input/change
//       {"click":"selector"},                            // 点击（等价 el.click()）
//       {"waitMs":800},                                  // 固定等待
//       {"waitForRequest":{"urlContains":"/orders/create-and-pay","timeoutMs":8000}}, // 等某请求拿到响应
//       {"emulate":{"width":390,"height":844,"deviceScaleFactor":2,"mobile":true}},   // 临时改设备尺寸
//       {"eval":"..."},                                  // 任意取数（结果进 steps[].value）
//       {"capture":true}                                 // 打点：记录自上次以来的 exceptions/consoleErrors/网络非2xx
//     ],
//     "captureBodies": ["/api/v1/orders/create-and-pay"],   // 结束时取这些请求的响应体（判业务 status_code）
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
import { pathToFileURL } from 'node:url'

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

export function parseArgs(argv) {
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

export function buildPlan(args) {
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

// normalizeIntercept：把 plan.intercept 统一成 [{urlContains, method?, action}]。
export function normalizeIntercept(raw) {
  if (!Array.isArray(raw)) return []
  return raw.map((r) => {
    if (!r || typeof r !== 'object') return null
    const urlContains = String(r.urlContains || r.url_pattern || '')
    const method = r.method ? String(r.method).toUpperCase() : ''
    let action = r.action
    if (!action) action = r.fail ? 'fail' : r.fulfill ? r.fulfill : 'continue'
    return { urlContains, method, action }
  }).filter(Boolean)
}

// matchIntercept：返回命中的规则（url 子串 + 可选 method 精确匹配）。
export function matchIntercept(rules, method, url) {
  for (const rule of rules) {
    if (rule.method && rule.method !== method) continue
    if (rule.urlContains && !url.includes(rule.urlContains)) continue
    return rule
  }
  return null
}

async function run(plan) {
  const chrome = resolveChrome()
  if (!chrome) {
    const err = new Error('未找到 Chrome/Edge，请设 CHROME_PATH 或安装 Chrome/Edge')
    err.probeUnavailable = true
    throw err
  }
  const { cdp, close } = await launch(chrome, plan.viewport)
  const out = { probe_ok: false, url: plan.url, title: '', exceptions: [], consoleErrors: [], network: [], intercepts: [], steps: [], samples: [], captures: [], responseBodies: [], navigations: [], withinDoc: [], snapshot: null }
  const requests = new Map()
  const interceptedIds = new Set()
  const reportedBad = new Set()
  let pendingRequests = 0
  let lastExcIdx = 0
  let lastConsoleIdx = 0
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
      pendingRequests++
      requests.set(p.requestId, { method: p.request.method, url: p.request.url, status: null, type: p.type })
    })
    cdp.on('Network.responseReceived', (p, s) => {
      if (s !== sessionId) return
      const r = requests.get(p.requestId)
      if (r) { r.status = p.response.status; r.type = p.type }
    })
    // captureBodies 的请求在 loadingFinished 当场取响应体：结算成功会从 /pay 跳走
    // （甚至跨域跳网关），到 plan 结束时的 renderer 已换页/换进程，再 getResponseBody
    // 会拿不到 body（只剩空串），判据就看不到业务 status_code。这里在响应完成时先存。
    cdp.on('Network.loadingFinished', async (p, s) => {
      if (s !== sessionId) return
      if (pendingRequests > 0) pendingRequests--
      const r = requests.get(p.requestId)
      if (!r || r.bodyStored || r.capturePending) return
      if (!Array.isArray(plan.captureBodies) || !plan.captureBodies.some((x) => r.url.includes(String(x)))) return
      r.capturePending = true
      try {
        const body = await cdp.send('Network.getResponseBody', { requestId: p.requestId }, sessionId)
        const text = body.base64Encoded ? Buffer.from(body.body, 'base64').toString('utf8') : body.body
        r.body = String(text).slice(0, 4000)
        r.bodyStored = true
      } catch (e) {
        r.bodyError = String(e.message).slice(0, 200)
        r.bodyStored = true
      } finally {
        r.capturePending = false
      }
    })
    cdp.on('Network.loadingFailed', (p, s) => {
      if (s !== sessionId) return
      if (pendingRequests > 0) pendingRequests--
    })

    // 导航轨迹：整页导航（frameNavigated）与 SPA 路由内跳（navigatedWithinDocument）。
    // 判据要看「结算提交后跳 /pay?order_no=... 再跳网关」这类跨页轨迹，必须靠它。
    // 每个轨迹点带上当时的 exceptions/consoleErrors 计数：结算链「全程 0 JS 错误」要按
    // 跳 /pay 那一刻的计数判（其后再跳网关时在途请求被中断不算结算链的 JS 错误）。
    cdp.on('Page.frameNavigated', (p, s) => {
      if (s !== sessionId) return
      const fr = p.frame || {}
      if (fr.parentId) return
      out.navigations.push({ url: fr.url || '', exc: out.exceptions.length, cerr: out.consoleErrors.length })
    })
    cdp.on('Page.navigatedWithinDocument', (p, s) => {
      if (s !== sessionId) return
      out.withinDoc.push({ url: p.url || '', exc: out.exceptions.length, cerr: out.consoleErrors.length })
    })

    // 请求拦截：CDP Fetch 域。命中规则 → failRequest / fulfillRequest；否则 continueRequest。
    const interceptRules = normalizeIntercept(plan.intercept)
    if (interceptRules.length > 0) {
      cdp.on('Fetch.requestPaused', async (p, s) => {
        if (s !== sessionId) return
        const { requestId, request } = p
        const method = (request && request.method) || ''
        const url = (request && request.url) || ''
        const rule = matchIntercept(interceptRules, method, url)
        try {
          if (rule && rule.action === 'fail') {
            interceptedIds.add(requestId)
            out.intercepts.push({ method, url, action: 'fail' })
            await cdp.send('Fetch.failRequest', { requestId, errorReason: 'Aborted' }, sessionId)
          } else if (rule && rule.action && typeof rule.action === 'object') {
            interceptedIds.add(requestId)
            const bodyStr = String(rule.action.body ?? '')
            const st = Number(rule.action.status || 200)
            out.intercepts.push({ method, url, action: 'fulfill', status: st })
            await cdp.send('Fetch.fulfillRequest', {
              requestId,
              responseCode: st,
              responseHeaders: [{ name: 'Content-Type', value: String(rule.action.contentType || 'application/json; charset=utf-8') }],
              body: Buffer.from(bodyStr, 'utf8').toString('base64'),
            }, sessionId)
          } else {
            await cdp.send('Fetch.continueRequest', { requestId }, sessionId)
          }
        } catch {
          // 请求可能已取消；忽略，避免拖垮整轮探针。
        }
      })
      await cdp.send('Fetch.enable', { patterns: [{ urlPattern: '*', requestStage: 'Request' }] }, sessionId)
    }

    if (plan.viewport) {
      await cdp.send('Emulation.setDeviceMetricsOverride', {
        width: plan.viewport.width,
        height: plan.viewport.height,
        deviceScaleFactor: plan.viewport.deviceScaleFactor || 1,
        mobile: !!plan.viewport.mobile,
      }, sessionId)
    }

    const evalExpr = async (expr) => {
      const res = await cdp.send('Runtime.evaluate', { expression: expr, returnByValue: true, awaitPromise: true }, sessionId)
      if (res.exceptionDetails) {
        const ex = res.exceptionDetails
        return { ok: false, error: (ex.exception && ex.exception.description) || ex.text }
      }
      return { ok: true, value: res.result ? res.result.value : undefined }
    }

    // waitQuiet：等网络安静下来（在途请求归零连续两次）。SPA 的异步路由 chunk /
    // 数据请求都算在途 —— 不等它落定就取数，会把「页面还没渲染好」误读成「页面没这内容」。
    // 这是通用加固：不改任何判据的判定条件，只让读数落在页面真正就绪之后。
    const waitQuiet = async (timeoutMs = 3000) => {
      const cap = Number(timeoutMs || 0)
      if (cap <= 0) return false
      const deadline = Date.now() + cap
      let zeroHits = 0
      while (Date.now() < deadline) {
        await sleep(200)
        if (pendingRequests === 0) {
          zeroHits++
          if (zeroHits >= 2) return true
        } else {
          zeroHits = 0
        }
      }
      return false
    }

    // waitReady：等页面真正渲染出内容（document.body 非空）。固定 settle 之外再加一道：
    // vite dev 冷编译某些路由 chunk 时，HTML 壳已到但应用还没挂载（body 为空），
    // 此时取数会把「还没渲染好」读成「页面没这内容」。这是通用加固，不改判据判定条件。
    const waitReady = async (timeoutMs = 8000) => {
      const cap = Number(timeoutMs || 0)
      if (cap <= 0) return false
      const deadline = Date.now() + cap
      while (Date.now() < deadline) {
        const r = await evalExpr(`!!(document.body && (document.body.innerText || '').trim().length > 0)`)
        if (r.ok && r.value) {
          // 再隔 700ms 复核一次：vite dev 发现新依赖/路由 chunk 时会触发整页 reload，
          // 「刚渲染出来」可能随即被 reload 清空 —— 要等渲染「稳住」再取数。
          await sleep(700)
          const again = await evalExpr(`!!(document.body && (document.body.innerText || '').trim().length > 0)`)
          if (again.ok && again.value) return true
          continue
        }
        await sleep(200)
      }
      return false
    }

    // 页面加载：localStorage 预置必须在目标页首次导航「之前」完成。
    const navigate = async (url, settleMs) => {
      await cdp.send('Page.navigate', { url }, sessionId)
      await sleep(settleMs == null ? (plan.settleMs || 2500) : settleMs)
      await waitQuiet(plan.quietWaitMs == null ? 3000 : plan.quietWaitMs)
      await waitReady(plan.readyWaitMs == null ? 12000 : plan.readyWaitMs)
    }

    if (plan.storage && typeof plan.storage === 'object') {
      const origin = new URL(plan.url).origin + '/'
      await cdp.send('Page.navigate', { url: origin }, sessionId)
      await sleep(1200)
      const kv = JSON.stringify(plan.storage)
      await cdp.send('Runtime.evaluate', { expression: `(() => { const o=${kv}; for (const k in o) localStorage.setItem(k, o[k]); return true; })()`, returnByValue: true }, sessionId)
      await cdp.send('Page.navigate', { url: plan.url }, sessionId)
      await sleep(plan.settleMs || 2500)
      await waitQuiet(plan.quietWaitMs == null ? 3000 : plan.quietWaitMs)
      await waitReady(plan.readyWaitMs == null ? 12000 : plan.readyWaitMs)
    } else {
      await cdp.send('Page.navigate', { url: plan.url }, sessionId)
      await sleep(plan.settleMs || 2500)
      await waitQuiet(plan.quietWaitMs == null ? 3000 : plan.quietWaitMs)
      await waitReady(plan.readyWaitMs == null ? 12000 : plan.readyWaitMs)
    }

    // captureNow：把「自上次打点以来的」exceptions / consoleErrors / admin 非 2xx 记进一条 capture。
    const captureNow = async (label) => {
      const loc = await evalExpr(`location.pathname + (location.search || '')`)
      const newExc = out.exceptions.slice(lastExcIdx)
      const newConsole = out.consoleErrors.slice(lastConsoleIdx)
      lastExcIdx = out.exceptions.length
      lastConsoleIdx = out.consoleErrors.length
      const bad = []
      for (const [id, r] of requests) {
        if (reportedBad.has(id)) continue
        if (r.status != null && r.status >= 400) {
          reportedBad.add(id)
          bad.push({ method: r.method, url: r.url, status: r.status })
        }
      }
      out.captures.push({
        label: label || (loc.ok ? loc.value : ''),
        url: loc.ok ? loc.value : '',
        exceptions: newExc.slice(),
        consoleErrors: newConsole.slice(),
        badResponses: bad,
      })
    }

    const waitForSelector = async (selector, timeoutMs = 6000) => {
      const deadline = Date.now() + Number(timeoutMs)
      while (Date.now() < deadline) {
        const r = await evalExpr(`!!document.querySelector(${JSON.stringify(selector)})`)
        if (r.ok && r.value) return true
        await sleep(150)
      }
      return false
    }

    const waitForRequest = async (spec) => {
      const urlContains = String(spec.urlContains || spec.url || '')
      const method = spec.method ? String(spec.method).toUpperCase() : ''
      const timeoutMs = Number(spec.timeoutMs || 8000)
      const deadline = Date.now() + timeoutMs
      while (Date.now() < deadline) {
        for (const r of requests.values()) {
          if (r.status == null) continue
          if (method && r.method !== method) continue
          if (urlContains && !r.url.includes(urlContains)) continue
          return { ok: true, status: r.status, url: r.url }
        }
        await sleep(120)
      }
      return { ok: false }
    }

    const fillSelector = async (spec) => {
      const selector = spec.selector || spec.sel
      const value = spec.value == null ? '' : String(spec.value)
      return evalExpr(`(() => {
        const el = document.querySelector(${JSON.stringify(selector)});
        if (!el) return { ok: false, error: 'selector not found' };
        const proto = el.tagName === 'TEXTAREA' ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
        const setter = Object.getOwnPropertyDescriptor(proto, 'value').set;
        setter.call(el, ${JSON.stringify(value)});
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new Event('change', { bubbles: true }));
        el.dispatchEvent(new Event('blur', { bubbles: true }));
        return { ok: true, value: el.value };
      })()`)
    }

    const doEmulate = async (vp) => {
      await cdp.send('Emulation.setDeviceMetricsOverride', {
        width: Number(vp.width) || 1280,
        height: Number(vp.height) || 900,
        deviceScaleFactor: Number(vp.deviceScaleFactor || vp.dpr || 1),
        mobile: !!vp.mobile,
      }, sessionId)
    }

    for (const step of plan.steps || []) {
      if (step.waitMs != null) { await sleep(step.waitMs); out.steps.push({ waitMs: step.waitMs, ok: true }); continue }
      if (step.goto) {
        await navigate(step.goto, step.settleMs)
        const loc = await evalExpr(`location.pathname + (location.search || '')`)
        out.steps.push({ goto: step.goto, ok: true, url: loc.ok ? loc.value : '' })
        continue
      }
      if (step.emulate) {
        await doEmulate(step.emulate)
        out.steps.push({ emulate: step.emulate, ok: true })
        continue
      }
      if (step.fill) {
        const spec = typeof step.fill === 'object' ? step.fill : { selector: step.selector, value: step.value }
        const r = await fillSelector(spec)
        out.steps.push({ fill: spec.selector, ok: r.ok, value: r.value, error: r.error })
        continue
      }
      if (step.waitForRequest) {
        const r = await waitForRequest(step.waitForRequest)
        out.steps.push({ waitForRequest: step.waitForRequest, ...r })
        continue
      }
      if (step.waitFor) {
        const found = await waitForSelector(step.waitFor, step.timeoutMs || 6000)
        out.steps.push({ waitFor: step.waitFor, timeoutMs: step.timeoutMs || 6000, ok: found })
        continue
      }
      if (step.click) {
        const sel = typeof step.click === 'object' ? step.click.selector : step.click
        const idx = typeof step.click === 'object' && Number.isInteger(step.click.index) ? step.click.index : 0
        const r = await evalExpr(`(() => { const els=document.querySelectorAll(${JSON.stringify(sel)}); const el=els[${idx}]; if(!el) return {ok:false,error:'selector not found ('+els.length+')'}; el.click(); return {ok:true,text:(el.textContent||'').trim().slice(0,60)}; })()`)
        out.steps.push({ click: sel, ...(r.value || { ok: r.ok, error: r.error }) })
        continue
      }
      if (step.capture) {
        await captureNow(typeof step.capture === 'string' ? step.capture : (step.label || ''))
        out.steps.push({ capture: step.label || '', ok: true })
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

    // captureBodies：对指定 url 子串的已完成请求取响应体（判业务 status_code，而非 HTTP 状态）。
    if (Array.isArray(plan.captureBodies) && plan.captureBodies.length > 0) {
      for (const [rid, r] of requests) {
        if (r.status == null) continue
        if (!plan.captureBodies.some((s) => r.url.includes(String(s)))) continue
        if (r.bodyStored && r.body != null) {
          out.responseBodies.push({ method: r.method, url: r.url, status: r.status, body: r.body })
          continue
        }
        if (r.bodyStored && r.bodyError) {
          out.responseBodies.push({ method: r.method, url: r.url, status: r.status, error: r.bodyError })
          continue
        }
        try {
          const body = await cdp.send('Network.getResponseBody', { requestId: rid }, sessionId)
          const text = body.base64Encoded ? Buffer.from(body.body, 'base64').toString('utf8') : body.body
          out.responseBodies.push({ method: r.method, url: r.url, status: r.status, body: String(text).slice(0, 4000) })
        } catch (e) {
          out.responseBodies.push({ method: r.method, url: r.url, status: r.status, error: String(e.message).slice(0, 200) })
        }
      }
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

// CLI 入口：仅在直接执行本文件时运行（被 import 时只导出纯函数，供自测驱动）。
async function main() {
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
}

const invokedDirectly = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href
if (invokedDirectly) await main()
