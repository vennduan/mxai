#!/usr/bin/env node
// measure-image-variants-manifest 按「清单」测量商品图档位（item 509 验收用，严格白名单）。
//
// 为什么不用普通页面测量：生产上请求一个**不存在**的档位 URL 会被应用惰性物化
// （现场生成并落盘，见 internal/platform/http/uploadfs/handler.go 的 serveDerivedVariant → cacheVariant），
// 也就是「探测档位 URL」其实会写生产盘。
// 本脚本因此只做两件事：
//   1. 只请求清单里列出的 URL（清单 = 允许触碰的档位文件）；
//   2. 用本地 file:// 页面模拟前端的 srcset/sizes 选择，测「浏览器挑了哪一档」。
//
// 清单格式（JSON 数组）：
//   [
//     { "slug": "github-copilot-sub",
//       "original": "/uploads/product/2026/12/de429158-ae46-4c9b-ba09-5d5e4accfbcf.png",
//       "cssWidth": 232.8 },
//     ...
//   ]
// 脚本会把每个原图展开成 14 个档位 URL（<base>-<width>.<ext>），请求它们、记录状态与
// 真实像素宽度，并按「CSS 像素 × DPR」算出浏览器应当挑中的那一档做核对。
//
// 用法：
//   node scripts/measure-image-variants-manifest.mjs --manifest manifest.json --base https://aisubs.xyz \
//     --dpr 1,2,3 --json out.json --out report.md
//
// 退出码：0 = 全部通过；1 = 有违反项；2 = 清单/参数问题。

import { mkdtempSync, rmSync, writeFileSync, readFileSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const CANONICAL_WIDTHS = [64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960, 1280, 1600]

function parseArgs(argv) {
  const args = { dprs: [1], viewport: '1280x900', base: '', manifest: '', json: '', out: '', skipWidths: [], concurrency: 8 }
  for (let i = 2; i < argv.length; i++) {
    const key = argv[i]
    if (!key.startsWith('--')) continue
    const name = key.slice(2)
    if (name === 'help') {
      args.help = true
      continue
    }
    const value = argv[++i]
    if (name === 'dpr') args.dprs = value.split(',').map(Number)
    else if (name === 'skip-widths') args.skipWidths = value.split(',').map(Number)
    else if (name === 'concurrency') args.concurrency = Number(value)
    else args[name] = value
  }
  return args
}

// variantURL 按后端命名规则推导档位地址。
function variantURL(base, original, width) {
  const clean = original.split('?')[0]
  const dot = clean.lastIndexOf('.')
  if (dot < 0) return null
  const ext = clean.slice(dot).toLowerCase()
  if (ext !== '.jpg' && ext !== '.jpeg' && ext !== '.png') return null
  return `${base.replace(/\/$/, '')}${clean.slice(0, dot)}-${width}${clean.slice(dot)}`
}

// imageWidth 解析图片头拿真实像素宽度（PNG 读 IHDR，JPEG 扫 SOF），不解码像素。
function imageWidth(buffer) {
  if (buffer.length >= 24 && buffer[0] === 0x89 && buffer[1] === 0x50 && buffer[2] === 0x4e && buffer[3] === 0x47) {
    return buffer.readUInt32BE(16)
  }
  if (buffer.length >= 4 && buffer[0] === 0xff && buffer[1] === 0xd8) {
    let offset = 2
    while (offset + 9 < buffer.length) {
      if (buffer[offset] !== 0xff) {
        offset++
        continue
      }
      const marker = buffer[offset + 1]
      if (marker >= 0xc0 && marker <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(marker)) {
        return buffer.readUInt16BE(offset + 7)
      }
      const length = buffer.readUInt16BE(offset + 2)
      if (length < 2) return null
      offset += 2 + length
    }
  }
  return null
}

async function probe(url) {
  const started = Date.now()
  try {
    const response = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(20000) })
    const buffer = Buffer.from(await response.arrayBuffer())
    return {
      url,
      status: response.status,
      bytes: buffer.length,
      width: imageWidth(buffer),
      contentType: response.headers.get('content-type') || '',
      elapsedMs: Date.now() - started,
    }
  } catch (error) {
    return { url, status: 0, bytes: 0, width: null, contentType: '', elapsedMs: Date.now() - started, error: String(error) }
  }
}

const CHROME_CANDIDATES = [
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
]

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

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
        if (message.error) reject(new Error(message.error.message))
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

async function launchChrome(chromePath, viewport) {
  const userDataDir = mkdtempSync(join(tmpdir(), 'variant-manifest-'))
  const { width, height } = viewport
  const { spawn } = await import('node:child_process')
  const child = spawn(
    chromePath,
    [
      '--headless=new',
      '--disable-gpu',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-extensions',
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
      } catch {}
    },
  }
}

// harnessHTML 生成本地测量页：每个商品一个 <img>，srcset 就是它的 14 个档位，
// sizes 固定成清单里的 CSS 宽度。浏览器按 DPR 挑档，脚本读 currentSrc。
function harnessHTML(items, base, skipWidths = []) {
  const blocks = items.map((item) => {
    const cssWidth = item.cssWidth ?? 232.8
    const srcset = CANONICAL_WIDTHS.filter((w) => !skipWidths.includes(w)).map((w) => {
      const url = variantURL(base, item.original, w)
      return url ? `${url} ${w}w` : ''
    }).filter(Boolean).join(', ')
    const originalUrl = `${base.replace(/\/$/, '')}${item.original}`
    return `<figure><img id="${item.slug}" src="${originalUrl}" srcset="${srcset}" sizes="${cssWidth}px" width="${cssWidth}" height="${cssWidth}" alt=""><figcaption>${item.slug}</figcaption></figure>`
  })
  // 页内 JS 复刻生产前端「档位失败 → 去掉 srcset、回落 src 原图」的兜底：
  // frontend/user/src/composables/useImageSrcSet.ts 的 markFailed + ProductCard.vue 的 @error。
  // 没有这段，浏览器拿到 404 的档位后不会自动回落 src（Chrome 停在错误图），
  // 我们就测不到「生产上用户最终看到的是哪张图」。
  const fallbackJS = `
    document.querySelectorAll('img').forEach((img) => {
      img.addEventListener('error', () => {
        if (img.hasAttribute('srcset')) {
          img.removeAttribute('srcset');
          img.setAttribute('data-fell-back', '1');
        } else {
          img.setAttribute('data-final-error', '1');
        }
      });
    });
  `
  return `<!doctype html><html><head><meta charset="utf-8"><title>variant manifest</title>
<style>body{margin:0;font:12px monospace}figure{display:inline-block;margin:0;width:240px}img{width:100%;height:auto;display:block}</style>
</head><body>${blocks.join('\n')}<script>${fallbackJS}</script></body></html>`
}

const PAGE_EVAL = `
(() => Array.from(document.images).map((img) => ({
  id: img.id,
  src: img.currentSrc || img.src || '',
  natural: img.naturalWidth || 0,
  cssWidth: Math.round(img.getBoundingClientRect().width * 100) / 100,
  dpr: window.devicePixelRatio || 1,
  fellBack: img.getAttribute('data-fell-back') === '1',
  finalError: img.getAttribute('data-final-error') === '1',
})))()
`

async function main() {
  const args = parseArgs(process.argv)
  if (args.help || !args.manifest || !args.base) {
    console.log('用法: node scripts/measure-image-variants-manifest.mjs --manifest <json> --base <站点根> [--dpr 1,2,3] [--skip-widths 160] [--json out.json] [--out report.md]')
    console.log('--skip-widths：跳过这些宽度的档位请求（生产上「不存在的档位」会被惰性物化写盘，缺档要避开）')
    process.exit(args.help ? 0 : 2)
  }

  const items = JSON.parse(readFileSync(args.manifest, 'utf8'))
  if (!Array.isArray(items) || items.length === 0) {
    console.error('清单为空或格式不对')
    process.exit(2)
  }

  const chromePath = process.env.CHROME_PATH || CHROME_CANDIDATES.find((c) => existsSync(c))
  if (!chromePath) {
    console.error('找不到 Chrome，可用 CHROME_PATH 指定')
    process.exit(2)
  }

  const [width, height] = args.viewport.split('x').map(Number)
  const viewport = { width, height }
  const { cdp, close } = await launchChrome(chromePath, viewport)

  const results = []
  const violations = []
  try {
    // 第一步：服务端侧探测——只请求清单里展开出来的 URL（白名单内）。
    const probes = []
    for (const item of items) {
      for (const width2 of CANONICAL_WIDTHS) {
        if (args.skipWidths.includes(width2)) continue
        const url = variantURL(args.base, item.original, width2)
        if (url) probes.push({ slug: item.slug, width: width2, url })
      }
    }
    // 少量并发探测（静态文件读，8 路足够；串行在跨洲链路上要十几分钟）。
    const concurrency = Number(args.concurrency || 6)
    let done = 0
    for (let i = 0; i < probes.length; i += concurrency) {
      const batch = probes.slice(i, i + concurrency)
      const settled = await Promise.all(batch.map(async (probe2) => {
        const result = await probe(probe2.url)
        done++
        // 请求宽度与文件真实宽度分开存：probe() 的 width 是文件真实宽度，别覆盖请求宽度。
        return { slug: probe2.slug, requestedWidth: probe2.width, url: probe2.url, status: result.status, bytes: result.bytes, fileWidth: result.width, elapsedMs: result.elapsedMs }
      }))
      results.push(...settled)
      // 失败请求等一会儿再继续，避免把瞬时的 fetch 失败当成「非 200」。
      if (settled.some((item) => item.status === 0)) {
        await sleep(300)
      }
      if (done % 50 < concurrency) {
        console.log(`已探测 ${done}/${probes.length}`)
      }
    }

    // 第二步：浏览器侧——本地 file:// 页面按 DPR 挑档，只引用清单里的 URL。
    const html = harnessHTML(items, args.base, args.skipWidths)
    const htmlPath = join(mkdtempSync(join(tmpdir(), 'variant-harness-')), 'index.html')
    writeFileSync(htmlPath, html, 'utf8')

    for (const dpr of args.dprs) {
      const { targetId } = await cdp.send('Target.createTarget', { url: 'about:blank' })
      const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: true })
      await cdp.send('Page.enable', {}, sessionId)
      await cdp.send('Network.enable', {}, sessionId)
      await cdp.send('Runtime.enable', {}, sessionId)
      await cdp.send('Network.setCacheDisabled', { cacheDisabled: true }, sessionId)
      await cdp.send('Network.clearBrowserCache', {}, sessionId)
      await cdp.send('Emulation.setDeviceMetricsOverride', {
        width, height, deviceScaleFactor: dpr, mobile: false,
      }, sessionId)
      const loaded = new Promise((resolve) => {
        cdp.on('Page.loadEventFired', (_params, session) => {
          if (session === sessionId) resolve()
        })
      })
      await cdp.send('Page.navigate', { url: `file:///${htmlPath.replace(/\\/g, '/')}` }, sessionId)
      await Promise.race([loaded, sleep(30000)])
      await sleep(1500)
      const evaluation = await cdp.send('Runtime.evaluate', { expression: PAGE_EVAL, returnByValue: true }, sessionId)
      const picked = evaluation.result.value || []
      await cdp.send('Target.closeTarget', { targetId })

      for (const image of picked) {
        const needed = Math.round(image.cssWidth * dpr)
        const expected = CANONICAL_WIDTHS.find((w) => w >= needed)
        const probeResult = results.find((r) => r.url === image.src)
        const record = {
          dpr,
          slug: image.id,
          cssWidth: image.cssWidth,
          needed,
          expectedTier: expected ?? null,
          pickedUrl: image.src,
          pickedFileWidth: probeResult ? probeResult.fileWidth : null,
          pickedStatus: probeResult ? probeResult.status : null,
          pickedBytes: probeResult ? probeResult.bytes : null,
          // 浏览器最终停在原图（src）上：档位失败 → 前端兜底去 srcset。
          fellBack: image.fellBack === true,
          finalError: image.finalError === true,
        }
        results.push(record)
        if (probeResult && probeResult.status === 0) {
          // status 0 = 本次请求没拿到响应（超时/连接被拒），不是「404」；
          // 单独列出来，避免把瞬时网络失败当成档位不存在。
          violations.push({ dpr, slug: image.id, kind: '请求失败（未拿到响应）', detail: image.src })
        } else if (probeResult && probeResult.status !== 200) {
          violations.push({
            dpr, slug: image.id, kind: '所选档位非 200',
            detail: `${probeResult.status} ${image.src}${image.fellBack ? '（已回落原图）' : ''}`,
          })
        }
        if (record.pickedFileWidth && expected && record.pickedFileWidth !== expected) {
          violations.push({ dpr, slug: image.id, kind: '所选档位宽度不符', detail: `期望 ${expected}px，实际文件 ${record.pickedFileWidth}px（${image.src}）` })
        }
        if (!/\-\d+\.(jpg|jpeg|png)$/i.test(image.src)) {
          violations.push({ dpr, slug: image.id, kind: '回落原图（未用档位）', detail: `${image.src}（CSS ${image.cssWidth}px × ${dpr} = ${needed}px）` })
        }
      }
    }
  } finally {
    await close()
  }

  const byDpr = new Map()
  for (const item of results) {
    if (!item.dpr) continue
    const list = byDpr.get(item.dpr) ?? []
    list.push(item)
    byDpr.set(item.dpr, list)
  }
  const summary = []
  for (const [dpr, list] of byDpr) {
    const pickedList = list.filter((x) => x.expectedTier !== undefined)
    const fellBack = pickedList.filter((x) => x.fellBack === true || !/\-\d+\.(jpg|jpeg|png)$/i.test(x.pickedUrl)).length
    summary.push({
      dpr,
      images: pickedList.length,
      fellBack,
      fellBackRatio: pickedList.length ? Number((fellBack / pickedList.length).toFixed(3)) : 0,
      bytes: pickedList.reduce((sum, x) => sum + (x.pickedBytes ?? 0), 0),
    })
  }

  console.log('== 汇总 ==')
  for (const item of summary) {
    console.log(`dpr=${item.dpr}  商品图 ${item.images} 张  回落原图 ${item.fellBack} 张（${(item.fellBackRatio * 100).toFixed(0)}%）  所选档位合计 ${item.bytes}B`)
  }
  console.log(`\n违反项：${violations.length}`)
  for (const violation of violations.slice(0, 40)) {
    console.log(`- [dpr=${violation.dpr}] ${violation.kind}：${violation.detail}`)
  }
  if (violations.length > 40) console.log(`- …其余 ${violations.length - 40} 项见 JSON 输出`)

  if (args.json) {
    writeFileSync(args.json, JSON.stringify({ base: args.base, summary, results, violations }, null, 2))
    console.log(`\nJSON 已写入 ${args.json}`)
  }
  if (args.out) {
    const lines = []
    lines.push('# 商品图档位测量（清单模式）')
    lines.push('')
    lines.push(`- 站点：${args.base}`)
    lines.push(`- 清单：${args.manifest}（${items.length} 个商品）`)
    lines.push(`- 生成时间：${new Date().toISOString()}`)
    lines.push('')
    lines.push('## 汇总')
    lines.push('')
    lines.push('| DPR | 商品图 | 回落原图 | 回落比例 | 所选档位合计字节 |')
    lines.push('| --- | --- | --- | --- | --- |')
    for (const item of summary) {
      lines.push(`| ${item.dpr} | ${item.images} | ${item.fellBack} | ${(item.fellBackRatio * 100).toFixed(0)}% | ${item.bytes} |`)
    }
    lines.push('')
    lines.push(`## 违反项（${violations.length}）`)
    lines.push('')
    if (violations.length === 0) lines.push('无')
    else for (const violation of violations) lines.push(`- [dpr=${violation.dpr}] ${violation.kind}：${violation.detail}`)
    lines.push('')
    lines.push('## 逐图明细')
    lines.push('')
    lines.push('| DPR | slug | CSS 宽 | 需要像素 | 应挑档位 | 所选 URL | 文件宽度 | 状态 | 字节 |')
    lines.push('| --- | --- | --- | --- | --- | --- | --- | --- | --- |')
    for (const item of results.filter((x) => x.expectedTier !== undefined)) {
      lines.push(`| ${item.dpr} | ${item.slug} | ${item.cssWidth} | ${item.needed} | ${item.expectedTier} | ${item.pickedUrl} | ${item.pickedFileWidth ?? '-'} | ${item.pickedStatus ?? '-'} | ${item.pickedBytes ?? '-'} |`)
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
