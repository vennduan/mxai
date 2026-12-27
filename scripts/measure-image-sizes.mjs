#!/usr/bin/env node
// measure-image-sizes 用真实浏览器测量商品图的「实际下载档位」与首屏开销（item 509 验收用）。
//
// 判据（item 509 done-means）：
//   ① 浏览器实际下载的图片像素宽度 ≈ CSS 显示宽度 × DPR（不是原图回落）；
//   ② 页面请求的档位 URL 全部 200（存在、不 404、不回落原图）；
//   ③ 首屏总字节与 LCP **只作结果记录**，不作验收线（见 docs/ 里的验收方案）。
//
// 实现：无第三方依赖，直接用 Node 内置 WebSocket 驱动 Chrome DevTools Protocol。
// 每个 run 用一个全新标签页（不缓存），记录：
//   - Network.responseReceived：图片请求的 URL、状态码、传输字节；
//   - performance.getEntriesByType('resource')：图片 transferSize / decodedBodySize；
//   - PerformanceObserver(largest-contentful-paint)：LCP；
//   - document.images：currentSrc / naturalWidth / CSS 宽度 / 是否在首屏。
//
// 只做 GET 与页面加载，不写任何数据，可以直接打生产。
//
// 用法：
//   node scripts/measure-image-sizes.mjs --url https://aisubs.xyz/ --runs 10
//   node scripts/measure-image-sizes.mjs --url http://127.0.0.1:8080/ --runs 10 \
//     --viewport 1280x900 --dpr 1,2,3 --json out.json --out report.md
//
// 退出码：0 = ① ② 全部通过（③ 只记录），1 = 有违反项。

import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const CANONICAL_WIDTHS = [64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960, 1280, 1600]

function parseArgs(argv) {
  const args = {
    url: '',
    runs: 10,
    viewport: '1280x900',
    dprs: [1],
    chrome: process.env.CHROME_PATH || '',
    json: '',
    out: '',
    settleMs: 2500,
    dump: false,
  }
  for (let i = 2; i < argv.length; i++) {
    const key = argv[i]
    if (!key.startsWith('--')) continue
    const name = key.slice(2)
    if (name === 'help') {
      args.help = true
      continue
    }
    const value = argv[++i]
    if (name === 'runs' || name === 'settle-ms') args[name] = Number(value)
    else if (name === 'dump') args.dump = value === 'true' || value === '1' || value === undefined
    else if (name === 'dpr') args.dprs = value.split(',').map(Number)
    else args[name] = value
  }
  return args
}

const CHROME_CANDIDATES = [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
]

async function resolveChrome(explicit) {
  if (explicit) return explicit
  const { existsSync } = await import('node:fs')
  for (const candidate of CHROME_CANDIDATES) {
    if (existsSync(candidate)) return candidate
  }
  throw new Error(`找不到 Chrome，可用 --chrome <path> 指定（候选：${CHROME_CANDIDATES.join(', ')}）`)
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

// CDP 客户端：一条 WebSocket 承载全部命令与事件。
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

async function launchChrome(chromePath, viewport, deviceScaleFactor) {
  const userDataDir = mkdtempSync(join(tmpdir(), 'image-size-measure-'))
  const { width, height } = viewport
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
      `--window-size=${width},${height}`,
      'about:blank',
    ],
    { stdio: ['ignore', 'ignore', 'ignore'] },
  )

  const { readFileSync, existsSync } = await import('node:fs')
  const portFile = join(userDataDir, 'DevToolsActivePort')
  let port = null
  for (let i = 0; i < 100; i++) {
    if (existsSync(portFile)) {
      const content = readFileSync(portFile, 'utf8').split('\n')
      if (content[0]) {
        port = Number(content[0])
        break
      }
    }
    await sleep(100)
  }
  if (!port) {
    child.kill()
    throw new Error('Chrome 启动失败：拿不到调试端口')
  }

  const version = await (await fetch(`http://127.0.0.1:${port}/json/version`)).json()
  const socket = new WebSocket(version.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true })
    socket.addEventListener('error', reject, { once: true })
  })

  return {
    cdp: new CDP(socket),
    async close() {
      try {
        socket.close()
      } catch {}
      child.kill()
      await sleep(500)
      try {
        rmSync(userDataDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
      } catch {
        // Chrome 可能还持有临时目录里的文件句柄：清理失败不影响测量结果。
      }
    },
  }
}

const LCP_SCRIPT = `
window.__lcp = 0;
window.__lcpUrl = '';
try {
  new PerformanceObserver((list) => {
    for (const entry of list.getEntries()) {
      window.__lcp = entry.startTime;
      window.__lcpUrl = entry.url || (entry.element && entry.element.currentSrc) || '';
    }
  }).observe({ type: 'largest-contentful-paint', buffered: true });
} catch (e) {}
`

const PAGE_EVAL = `
(() => {
  const viewportHeight = window.innerHeight;
  const images = Array.from(document.images).map((img) => {
    const rect = img.getBoundingClientRect();
    const cssWidth = Math.round(rect.width * 100) / 100;
    const natural = img.naturalWidth || 0;
    const dpr = window.devicePixelRatio || 1;
    return {
      src: img.currentSrc || img.src || '',
      natural,
      cssWidth,
      dpr,
      needed: Math.round(cssWidth * dpr),
      inViewport: rect.top < viewportHeight && rect.bottom > 0,
      hasVariant: /-\\d+\\.(jpg|jpeg|png)(\\?|$)/i.test(img.currentSrc || img.src || ''),
    };
  });
  const resources = performance.getEntriesByType('resource').map((entry) => ({
    name: entry.name,
    type: entry.initiatorType,
    transferSize: entry.transferSize,
    decodedBodySize: entry.decodedBodySize,
  }));
  return {
    lcp: window.__lcp || 0,
    lcpUrl: window.__lcpUrl || '',
    images,
    resources,
    nav: {
      ttfb: performance.getEntriesByType('navigation')[0]?.responseStart ?? 0,
      domContentLoaded: performance.getEntriesByType('navigation')[0]?.domContentLoadedEventEnd ?? 0,
      load: performance.getEntriesByType('navigation')[0]?.loadEventEnd ?? 0,
    },
  };
})()
`

async function measureRun(cdp, args, viewport, deviceScaleFactor) {
  const { targetId } = await cdp.send('Target.createTarget', { url: 'about:blank' })
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: true })

  const imageResponses = []
  cdp.on('Network.responseReceived', (params, session) => {
    if (session !== sessionId) return
    if (params.type !== 'Image' && params.type !== 'Other') return
    imageResponses.push({
      url: params.response.url,
      status: params.response.status,
      mimeType: params.response.mimeType,
      encodedDataLength: params.response.encodedDataLength || 0,
    })
  })

  // 关掉缓存：否则第二次 run 的 transferSize 恒为 0，首屏字节没法比。
  await cdp.send('Network.setCacheDisabled', { cacheDisabled: true }, sessionId)
  await cdp.send('Network.clearBrowserCache', {}, sessionId)
  await cdp.send('Page.enable', {}, sessionId)
  await cdp.send('Network.enable', {}, sessionId)
  await cdp.send('Runtime.enable', {}, sessionId)
  await cdp.send('Emulation.setDeviceMetricsOverride', {
    width: viewport.width,
    height: viewport.height,
    deviceScaleFactor,
    mobile: false,
  }, sessionId)
  await cdp.send('Page.addScriptToEvaluateOnNewDocument', { source: LCP_SCRIPT }, sessionId)

  const loaded = new Promise((resolve) => {
    cdp.on('Page.loadEventFired', (_params, session) => {
      if (session === sessionId) resolve()
    })
  })

  await cdp.send('Page.navigate', { url: args.url }, sessionId)
  await Promise.race([loaded, sleep(30000)])
  await sleep(args.settleMs)

  const evaluation = await cdp.send('Runtime.evaluate', {
    expression: PAGE_EVAL,
    returnByValue: true,
  }, sessionId)
  const data = evaluation.result.value || { images: [], resources: [], nav: {}, lcp: 0 }
  await cdp.send('Target.closeTarget', { targetId })

  return { ...data, imageResponses }
}

// 判定：实际下载宽度是否落在「CSS 像素 × DPR」的合理区间。
function judge(image) {
  if (!image.cssWidth || image.cssWidth <= 0) return { ok: true, note: '未布局，跳过' }
  if (!image.natural) return { ok: false, note: '图片未加载（naturalWidth=0）' }
  const needed = image.cssWidth * image.dpr
  const ratio = image.natural / needed
  if (ratio > 1.5) return { ok: false, note: `下载宽度 ${image.natural}px 超过需求 ${Math.round(needed)}px 的 1.5 倍` }
  if (ratio < 0.5) return { ok: false, note: `下载宽度 ${image.natural}px 明显小于需求 ${Math.round(needed)}px` }
  const picked = CANONICAL_WIDTHS.find((w) => w >= needed)
  if (picked && image.natural !== picked && image.natural !== image.cssWidth) {
    // 允许原图兜底（原图宽度通常等于展示宽度的物理像素），单独标注。
    return { ok: true, note: `下载宽度 ${image.natural}px 与应挑档 ${picked}px 不同` }
  }
  return { ok: true, note: `下载宽度 ${image.natural}px ≈ ${Math.round(needed)}px` }
}

function median(values) {
  if (values.length === 0) return 0
  const sorted = [...values].sort((a, b) => a - b)
  const mid = Math.floor(sorted.length / 2)
  return sorted.length % 2 === 0 ? (sorted[mid - 1] + sorted[mid]) / 2 : sorted[mid]
}

async function main() {
  const args = parseArgs(process.argv)
  if (args.help || !args.url) {
    console.log('用法: node scripts/measure-image-sizes.mjs --url <页面 URL> [--runs 10] [--viewport 1280x900] [--dpr 1,2,3] [--json out.json] [--out report.md]')
    process.exit(args.help ? 0 : 1)
  }

  const chromePath = await resolveChrome(args.chrome)
  const [width, height] = args.viewport.split('x').map(Number)
  const viewport = { width, height }
  const { cdp, close } = await launchChrome(chromePath, viewport, args.dprs[0])

  const allRuns = []
  try {
    for (const dpr of args.dprs) {
      for (let run = 1; run <= args.runs; run++) {
        const result = await measureRun(cdp, args, viewport, dpr)
        allRuns.push({ dpr, run, ...result })
        const imageBytes = result.resources
          .filter((r) => r.type === 'img' || /\.(png|jpe?g|webp|gif)(\?|$)/i.test(r.name))
          .reduce((sum, r) => sum + (r.transferSize || 0), 0)
        console.log(
          `dpr=${dpr} run=${run}/${args.runs}  LCP=${Math.round(result.lcp)}ms  图片字节=${imageBytes}  图片数=${result.images.length}`,
        )
        if (args.dump) {
          for (const image of result.images) {
            console.log(
              `    ${image.inViewport ? '首屏' : '    '}  natural=${String(image.natural).padStart(5)}px  css=${String(image.cssWidth).padStart(7)}px  x${image.dpr}  ${image.src}`,
            )
          }
        }
      }
    }
  } finally {
    await close()
  }

  // 汇总
  const summary = []
  const violations = []
  for (const dpr of args.dprs) {
    const runs = allRuns.filter((r) => r.dpr === dpr)
    const lcps = runs.map((r) => r.lcp)
    const bytes = runs.map((r) => r.resources
      .filter((r2) => r2.type === 'img' || /\.(png|jpe?g|webp|gif)(\?|$)/i.test(r2.name))
      .reduce((sum, r2) => sum + (r2.transferSize || 0), 0))
    summary.push({
      dpr,
      runs: runs.length,
      lcpMedianMs: Math.round(median(lcps)),
      lcpMinMs: Math.round(Math.min(...lcps)),
      lcpMaxMs: Math.round(Math.max(...lcps)),
      imageBytesMedian: median(bytes),
      imageBytesMin: Math.min(...bytes),
      imageBytesMax: Math.max(...bytes),
    })
  }

  for (const run of allRuns) {
    for (const response of run.imageResponses) {
      if (response.status !== 200) {
        violations.push({ dpr: run.dpr, run: run.run, kind: '档位请求非 200', detail: `${response.status} ${response.url}` })
      }
    }
    for (const image of run.images) {
      if (!image.inViewport) continue
      const verdict = judge(image)
      if (!verdict.ok) {
        violations.push({ dpr: run.dpr, run: run.run, kind: '下载宽度偏离', detail: `${image.src} → ${verdict.note}` })
      }
      if (image.cssWidth > 0 && image.natural && !image.hasVariant) {
        violations.push({
          dpr: run.dpr,
          run: run.run,
          kind: '回落原图（未用档位）',
          detail: `${image.src}（CSS ${image.cssWidth}px × ${image.dpr} = ${image.needed}px）`,
        })
      }
    }
  }

  const report = {
    url: args.url,
    viewport: args.viewport,
    generatedAt: new Date().toISOString(),
    summary,
    runs: allRuns.map((run) => ({
      dpr: run.dpr,
      run: run.run,
      lcpMs: Math.round(run.lcp),
      lcpUrl: run.lcpUrl,
      ttfbMs: Math.round(run.nav?.ttfb ?? 0),
      domContentLoadedMs: Math.round(run.nav?.domContentLoaded ?? 0),
      loadMs: Math.round(run.nav?.load ?? 0),
      imageBytes: run.resources
        .filter((r) => r.type === 'img' || /\.(png|jpe?g|webp|gif)(\?|$)/i.test(r.name))
        .reduce((sum, r) => sum + (r.transferSize || 0), 0),
      images: run.images,
      imageResponses: run.imageResponses,
    })),
    violations,
  }

  console.log('\n== 汇总 ==')
  for (const item of summary) {
    console.log(
      `dpr=${item.dpr}  LCP 中位 ${item.lcpMedianMs}ms（${item.lcpMinMs}–${item.lcpMaxMs}）  首屏图片字节中位 ${item.imageBytesMedian}B（${item.imageBytesMin}–${item.imageBytesMax}）`,
    )
  }
  console.log(`\n违反项：${violations.length}`)
  for (const violation of violations.slice(0, 40)) {
    console.log(`- [dpr=${violation.dpr} run=${violation.run}] ${violation.kind}：${violation.detail}`)
  }
  if (violations.length > 40) console.log(`- …其余 ${violations.length - 40} 项见 JSON 输出`)

  if (args.json) {
    writeFileSync(args.json, JSON.stringify(report, null, 2))
    console.log(`\nJSON 已写入 ${args.json}`)
  }
  if (args.out) {
    const lines = []
    lines.push(`# 商品图尺寸适配测量报告`)
    lines.push('')
    lines.push(`- 页面：${args.url}`)
    lines.push(`- 视口：${args.viewport}`)
    lines.push(`- 生成时间：${report.generatedAt}`)
    lines.push('')
    lines.push('## 汇总（③ 只作结果记录，不作验收线）')
    lines.push('')
    lines.push('| DPR | 次数 | LCP 中位 | LCP 最小 | LCP 最大 | 首屏图片字节中位 | 最小 | 最大 |')
    lines.push('| --- | --- | --- | --- | --- | --- | --- | --- |')
    for (const item of summary) {
      lines.push(`| ${item.dpr} | ${item.runs} | ${item.lcpMedianMs}ms | ${item.lcpMinMs}ms | ${item.lcpMaxMs}ms | ${item.imageBytesMedian}B | ${item.imageBytesMin}B | ${item.imageBytesMax}B |`)
    }
    lines.push('')
    lines.push(`## ①② 违反项（${violations.length}）`)
    lines.push('')
    if (violations.length === 0) lines.push('无')
    else for (const violation of violations) lines.push(`- [dpr=${violation.dpr} run=${violation.run}] ${violation.kind}：${violation.detail}`)
    lines.push('')
    lines.push('## 逐次原始输出')
    lines.push('')
    lines.push('| DPR | run | LCP(ms) | TTFB(ms) | DCL(ms) | load(ms) | 首屏图片字节 |')
    lines.push('| --- | --- | --- | --- | --- | --- | --- |')
    for (const run of report.runs) {
      lines.push(`| ${run.dpr} | ${run.run} | ${run.lcpMs} | ${run.ttfbMs} | ${run.domContentLoadedMs} | ${run.loadMs} | ${run.imageBytes} |`)
    }
    writeFileSync(args.out, lines.join('\n'))
    console.log(`报告已写入 ${args.out}`)
  }

  process.exit(violations.length === 0 ? 0 : 1)
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
