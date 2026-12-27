#!/usr/bin/env node
// check-image-variants 校验商品图档位 URL 的服务端契约（item 509 验收用）。
//
// 三件事：
//   1. 原图 URL 与 14 个档位 URL 全部 200（档位存在，不是 404）；
//   2. 每个档位响应体里的**真实像素宽度**等于请求的宽度（不是原图回落）；
//   3. 给定 CSS 显示宽度与 DPR，算出浏览器应当挑中的那一档，并确认它可用。
//
// 只发 GET，不写任何东西，可以直接打生产。
//
// 用法：
//   node scripts/check-image-variants.mjs --base https://aisubs.xyz \
//     --image /uploads/product/2026/12/xxxx.png
//   node scripts/check-image-variants.mjs --base http://127.0.0.1:8080 \
//     --image /uploads/product/2026/12/xxxx.png --css-width 225 --dpr 2
//
// 退出码：0 = 全部通过，1 = 有失败项。

const BACKEND_WIDTHS = [64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960, 1280, 1600]

function parseArgs(argv) {
  const args = { runs: 1 }
  for (let i = 2; i < argv.length; i++) {
    const key = argv[i]
    if (!key.startsWith('--')) continue
    const name = key.slice(2)
    if (name === 'help') {
      args.help = true
      continue
    }
    const value = argv[++i]
    if (name === 'css-width' || name === 'dpr' || name === 'runs') {
      args[name] = Number(value)
    } else {
      args[name] = value
    }
  }
  return args
}

// variantURL 按后端命名规则推导档位地址：<base>-<width>.<ext>。
function variantURL(base, image, width) {
  const clean = image.split('?')[0]
  const dot = clean.lastIndexOf('.')
  const slash = clean.lastIndexOf('/')
  if (dot < 0 || dot < slash) return null
  const ext = clean.slice(dot).toLowerCase()
  if (ext !== '.jpg' && ext !== '.jpeg' && ext !== '.png') return null
  return `${base.replace(/\/$/, '')}${clean.slice(0, dot)}-${width}${clean.slice(dot)}`
}

// imageWidth 直接解析图片头拿真实像素宽度：PNG 读 IHDR，JPEG 扫 SOF 标记。
// 不解码像素，几十 KB 的响应体足够判断。
function imageWidth(buffer) {
  if (buffer.length >= 24 && buffer[0] === 0x89 && buffer[1] === 0x50 && buffer[2] === 0x4e && buffer[3] === 0x47) {
    // PNG: 8 字节签名 + 4 长度 + 4 "IHDR" + 4 宽 + 4 高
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
      // SOF0..SOF15（跳过 DHT/DAC/RST 等非帧标记）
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
  const response = await fetch(url, { redirect: 'follow', signal: AbortSignal.timeout(20000) })
  const buffer = Buffer.from(await response.arrayBuffer())
  return {
    url,
    status: response.status,
    contentType: response.headers.get('content-type') || '',
    bytes: buffer.length,
    width: imageWidth(buffer),
    elapsedMs: Date.now() - started,
  }
}

async function main() {
  const args = parseArgs(process.argv)
  if (args.help || !args.base || !args.image) {
    console.log('用法: node scripts/check-image-variants.mjs --base <站点根> --image <原图路径> [--css-width N] [--dpr N]')
    process.exit(args.help ? 0 : 1)
  }

  const base = args.base.replace(/\/$/, '')
  const results = []
  const failures = []

  const original = await probe(`${base}${args.image}`)
  results.push(original)
  if (original.status !== 200) failures.push(`原图 ${original.url} 返回 ${original.status}`)
  else if (original.width == null) failures.push(`原图 ${original.url} 无法解析像素宽度`)

  for (const width of BACKEND_WIDTHS) {
    const url = variantURL(base, args.image, width)
    if (!url) {
      failures.push(`无法推导档位地址（只支持 .jpg/.jpeg/.png）: ${args.image}`)
      break
    }
    const result = await probe(url)
    results.push(result)
    if (result.status !== 200) {
      failures.push(`档位 ${url} 返回 ${result.status}`)
      continue
    }
    if (result.width == null) {
      failures.push(`档位 ${url} 响应体不是可识别的图片`)
      continue
    }
    if (result.width !== width) {
      failures.push(`档位 ${url} 真实宽度 ${result.width} ≠ 请求宽度 ${width}（回落原图或未真缩放）`)
    }
  }

  if (args.cssWidth && args.dpr) {
    const need = args.cssWidth * args.dpr
    const picked = BACKEND_WIDTHS.find((w) => w >= need)
    if (!picked) {
      failures.push(`档位目录覆盖不到 ${args.cssWidth}px @${args.dpr}x（需要 ${need}px）`)
    } else {
      const url = variantURL(base, args.image, picked)
      const result = await probe(url)
      results.push(result)
      console.log(`浏览器在 ${args.cssWidth}px @${args.dpr}x 应挑 ${picked}px 档 → ${url} → ${result.status}（真实宽度 ${result.width}）`)
      if (result.status !== 200) failures.push(`应挑档 ${url} 返回 ${result.status}`)
      if (picked > need * 1.5) failures.push(`应挑档 ${picked}px 超过需求 ${need}px 的 1.5 倍`)
    }
  }

  console.log('== 档位探测结果 ==')
  for (const result of results) {
    console.log(
      `${result.status}  ${String(result.width ?? '-').padStart(5)}px  ${String(result.bytes).padStart(8)}B  ${result.elapsedMs}ms  ${result.url}`,
    )
  }
  console.log('')
  if (failures.length > 0) {
    console.log(`== 失败 ${failures.length} 项 ==`)
    for (const failure of failures) console.log(`- ${failure}`)
    process.exit(1)
  }
  console.log('全部通过')
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
