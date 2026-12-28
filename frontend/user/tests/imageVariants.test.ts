import test from 'node:test'
import assert from 'node:assert/strict'

// image.ts 顶层读 import.meta.env.VITE_API_BASE_URL；测试环境等价于空串（同源）。
;(import.meta as any).env = (import.meta as any).env || {}
if ((import.meta as any).env.VITE_API_BASE_URL === undefined) {
  ;(import.meta as any).env.VITE_API_BASE_URL = ''
}

const {
  getImageSrcSet,
  getImageVariantUrl,
  IMAGE_VARIANT_WIDTHS,
} = await import('../src/utils/image.ts')

// item 1086：getImageSrcSet 只消费后端显式档位表，**不再按后缀推导**。
// 某档能否被服务端提供取决于原图真实像素宽度（RenderTierFormat 对 width ≥ 原图宽 /
// 派生不比原图小一律 404），前端只有 URL、拿不到宽度，因此任何固定宽度子集都不能保证
// 服务端提供——无表时过去推导出的每个 URL 都必然 404。现在无表直接返回空串，组件据此
// 不设 srcset、浏览器回落原图（不再依赖 markFailed 事后兜底）。
//
// getImageVariantUrl 仍是保留的档位地址拼接工具（后端契约测试据此核对镜像宽度集合），
// 这里单独验证它对 jpg/png 的推导结果，不再断言它参与 srcset。
test('getImageVariantUrl 仅对 jpg/png 拼出档位地址（保留的工具函数）', () => {
  for (const ext of ['jpg', 'png']) {
    const url = `/uploads/product/2026/12/uuid.${ext}`
    assert.equal(getImageVariantUrl(url, 480), `/uploads/product/2026/12/uuid-480.${ext}`)
  }
})

// 核心回归：无表时 getImageSrcSet 必须为空串，绝不吐任何档位 URL。
test('无表时 srcset 为空串（不再推导 IMAGE_VARIANT_WIDTHS 里的 960/1280/1600 等）', () => {
  for (const ext of ['jpg', 'png']) {
    const url = `/uploads/product/2026/12/uuid.${ext}`
    assert.equal(getImageSrcSet(url), '', `无表时 ${ext} 不应推导任何档位`)
    assert.equal(getImageSrcSet(url, null), '')
    assert.equal(getImageSrcSet(url, undefined), '')
    assert.equal(getImageSrcSet(url, {}), '')
    // 表里没有这张图（别的图有档）也算无表，同样空串。
    assert.equal(getImageSrcSet(url, { '/uploads/other.png': [{ width: 64, url: '/other-64.webp', format: 'webp' }] }), '')
  }
})

// 档位目录的形状决定「浏览器挑到的档位宽度 ≈ CSS 像素 × DPR」：
// 相邻两档比值过大时，需求刚好落在两档之间就会挑到明显偏大的档位。
test('档位目录升序且相邻比值 ≤ 1.5', () => {
  assert.ok(IMAGE_VARIANT_WIDTHS.length > 0)
  for (let i = 1; i < IMAGE_VARIANT_WIDTHS.length; i++) {
    const ratio = IMAGE_VARIANT_WIDTHS[i] / IMAGE_VARIANT_WIDTHS[i - 1]
    assert.ok(ratio <= 1.5, `ratio ${IMAGE_VARIANT_WIDTHS[i]}/${IMAGE_VARIANT_WIDTHS[i - 1]} = ${ratio} > 1.5`)
  }
})

// 前台真实的展示宽度 × DPR 都要能被档位目录覆盖（判据：item 509）。
test('档位目录覆盖前台展示宽度 × DPR', () => {
  const cases: Array<{ name: string; cssWidth: number; dpr: number; want: number }> = [
    { name: '列表缩略图 44px @1x', cssWidth: 44, dpr: 1, want: 64 },
    { name: '列表缩略图 44px @2x', cssWidth: 44, dpr: 2, want: 96 },
    { name: '详情页缩略图 64px @1x', cssWidth: 64, dpr: 1, want: 64 },
    { name: '详情页缩略图 64px @2x', cssWidth: 64, dpr: 2, want: 128 },
    { name: '详情页缩略图 64px @3x', cssWidth: 64, dpr: 3, want: 192 },
    { name: '商品卡封面 225px @1x', cssWidth: 225, dpr: 1, want: 240 },
    { name: '商品卡封面 225px @2x', cssWidth: 225, dpr: 2, want: 480 },
    { name: '商品卡封面 225px @3x', cssWidth: 225, dpr: 3, want: 768 },
    { name: '详情页主图 560px @1x', cssWidth: 560, dpr: 1, want: 640 },
    { name: '详情页主图 560px @2x', cssWidth: 560, dpr: 2, want: 1280 },
  ]
  for (const tc of cases) {
    const needed = tc.cssWidth * tc.dpr
    const picked = IMAGE_VARIANT_WIDTHS.find((w) => w >= needed) ?? IMAGE_VARIANT_WIDTHS[IMAGE_VARIANT_WIDTHS.length - 1]
    assert.equal(picked, tc.want, `${tc.name}: 需求 ${needed}px，应落到 ${tc.want} 档`)
    assert.ok(picked <= needed * 1.5, `${tc.name}: 档位 ${picked} 超过需求的 1.5 倍`)
  }
})

test('jpeg/webp/gif 不生成任何档位地址（不发 404 请求）', () => {
  // .jpeg：上传归一后不存在这种后缀的档位，列上只会让老图多一次 404。
  for (const ext of ['jpeg', 'webp', 'gif', 'svg']) {
    const url = `/uploads/product/2026/12/uuid.${ext}`
    assert.equal(getImageVariantUrl(url, 480), '')
    assert.equal(getImageSrcSet(url), '')
  }
})

test('扩展名大小写不敏感', () => {
  assert.equal(getImageVariantUrl('/uploads/a/b/uuid.PNG', 960), '/uploads/a/b/uuid-960.PNG')
  assert.equal(getImageVariantUrl('/uploads/a/b/uuid.WEBP', 960), '')
})

test('外部域名与非上传路径不生成档位', () => {
  assert.equal(getImageVariantUrl('https://cdn.example.com/x.jpg', 480), '')
  assert.equal(getImageVariantUrl('/assets/logo.png', 480), '')
  assert.equal(getImageSrcSet(''), '')
})

test('带 query 的原图仍能推导档位', () => {
  assert.equal(getImageVariantUrl('/uploads/a/b/uuid.png?v=2', 480), '/uploads/a/b/uuid-480.png')
})
const {
  getImageVariantMimeType,
  getLargestImageVariantUrl,
  resolveImageVariants,
} = await import('../src/utils/image.ts')

// 有显式档位表时优先用表：URL 与格式由后端给出（WebP 档扩展名不再是原图后缀），
// 不再按后缀猜。
test('有显式档位表时 srcset 直接使用表里的 webp 档', () => {
  const url = '/uploads/product/2026/12/uuid.png'
  const table = {
    [url]: [
      { width: 64, url: '/uploads/product/2026/12/uuid-64.webp', format: 'webp' },
      { width: 480, url: '/uploads/product/2026/12/uuid-480.webp', format: 'webp' },
    ],
  }
  assert.equal(
    getImageSrcSet(url, table),
    '/uploads/product/2026/12/uuid-64.webp 64w, /uploads/product/2026/12/uuid-480.webp 480w',
  )
  // 表项乱序也能按宽度升序拼出。
  const reversed = { [url]: [...table[url]].reverse() }
  assert.equal(getImageSrcSet(url, reversed), getImageSrcSet(url, table))
})

// 无表 / 空表 / 表里没有这张图：一律返回空串，不再回落推导（item 1086）。
// 断言这些情形「完全等于无表」——都应是空串，绝不产出任何档位 URL。
test('无表各情形均返回空串（不回落旧后缀推导）', () => {
  const url = '/uploads/product/2026/12/uuid.png'
  assert.equal(getImageSrcSet(url, null), '')
  assert.equal(getImageSrcSet(url, {}), '')
  assert.equal(getImageSrcSet(url, { '/uploads/other.png': [{ width: 64, url: '/x-64.webp', format: 'webp' }] }), '')
})

// 组件传入的可能是带域名的绝对 URL，表里是相对 URL：按 /uploads/ 后缀对齐。
test('显式档位表按 /uploads/ 后缀匹配绝对 URL 与相对 URL', () => {
  const relative = '/uploads/product/2026/12/uuid.png'
  const absolute = 'https://static.example.com/uploads/product/2026/12/uuid.png'
  const table = { [relative]: [{ width: 240, url: '/uploads/product/2026/12/uuid-240.webp', format: 'webp' }] }
  assert.equal(resolveImageVariants(absolute, table).length, 1)
  // 命中显式表时用表里的 URL；无表时会是空串，不会退回按后缀猜（外部域名前缀也猜不出档位）。
  assert.equal(getImageSrcSet(absolute, table), '/uploads/product/2026/12/uuid-240.webp 240w')
})

// 未知/缺失 format 的表项不参与 srcset；整张表都无效时返回空串（等价于无表）。
test('invalid format entries yield an empty srcset (no legacy derivation)', () => {
  const url = '/uploads/product/2026/12/uuid.png'
  assert.equal(getImageSrcSet(url, { [url]: [{ width: 64, url: '/uploads/x-64.avif', format: 'avif' }] }), '')
})

// 关键回归（§S-SRCSET-2）：srcset 里出现的每一个 URL 必须来自后端显式档位表；
// 绝不能出现按后缀推导出的 1280 / 1600 之类「盘上没有」的档位。
// 这条断言在以下两种错误实现下都会红：
//   A. 无表时回落推导（旧行为）→ 最后一条 getImageSrcSet(url) 非空即红；
//   B. 表命中又叠加推导 URL → 「每个 URL ∈ 表」的循环即红。
// 用生产口径的 12 档表（64..960，正好是内存里 984 字节基线那 35 张的形态），
// 断言 srcset 恰有 12 条、每条 URL 都在表内、且不含 1280 / 1600 后缀。
test('srcset 每条 URL 都是表里档位；无表 ⇒ 空串（§S-SRCSET-2）', () => {
  const url = '/uploads/product/2026/12/uuid.png'
  const onDiskWidths = [64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960]
  const table = {
    [url]: onDiskWidths.map((w) => ({
      width: w,
      url: `/uploads/product/2026/12/uuid-${w}.webp`,
      format: 'webp',
    })),
  }
  const srcset = getImageSrcSet(url, table)
  const entries = srcset.split(',').map((s) => s.trim()).filter(Boolean)
  assert.equal(entries.length, onDiskWidths.length, `srcset 条数 ${entries.length} != 表内档位 ${onDiskWidths.length}`)

  const urlsInSrcset = entries.map((entry) => entry.split(' ')[0])
  const tableUrls = new Set<string>(table[url].map((ref) => ref.url))
  for (const candidate of urlsInSrcset) {
    assert.ok(tableUrls.has(candidate), `srcset 出现表外 URL（可能来自后缀推导）: ${candidate}`)
  }
  for (const forbidden of [1280, 1600]) {
    const suffix = `uuid-${forbidden}.`
    assert.ok(
      !urlsInSrcset.some((candidate) => candidate.includes(suffix)),
      `srcset 出现了推导档 -${forbidden}，盘上不存在: ${urlsInSrcset.join(', ')}`,
    )
  }

  // 无表 ⇒ 空串：这是「回落路径不再吐 960/1280/1600 之类盘上不存在档位」的最直接守卫。
  assert.equal(getImageSrcSet(url), '', '无表时 srcset 必须是空串，不能回落 IMAGE_VARIANT_WIDTHS 推导')
})

test('getImageVariantMimeType maps backend formats', () => {
  assert.equal(getImageVariantMimeType('webp'), 'image/webp')
  assert.equal(getImageVariantMimeType('png'), 'image/png')
  assert.equal(getImageVariantMimeType('jpeg'), 'image/jpeg')
  assert.equal(getImageVariantMimeType('jpg'), 'image/jpeg')
  assert.equal(getImageVariantMimeType('avif'), '')
  assert.equal(getImageVariantMimeType(undefined), '')
})

test('getLargestImageVariantUrl picks the widest explicit variant', () => {
  const url = '/uploads/product/2026/12/uuid.png'
  const table = {
    [url]: [
      { width: 64, url: '/uploads/product/2026/12/uuid-64.webp', format: 'webp' },
      { width: 640, url: '/uploads/product/2026/12/uuid-640.webp', format: 'webp' },
      { width: 240, url: '/uploads/product/2026/12/uuid-240.webp', format: 'webp' },
    ],
  }
  assert.equal(getLargestImageVariantUrl(url, table), '/uploads/product/2026/12/uuid-640.webp')
  assert.equal(getLargestImageVariantUrl(url, null), '')
  assert.equal(getLargestImageVariantUrl('', table), '')
})
