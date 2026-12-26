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

// 前端白名单必须与后端 isDerivableImage 的派生集合一致：
// 后端只派生 jpeg/png；`.jpeg` 上传时已归一成 `.jpg`，所以前端只认 `.jpg`/`.png`，
// 其余后缀直接返回空串，否则每次加载都会先请求一个不存在的档位、吃一次 404。
test('jpg/png 推导出完整档位 srcset', () => {
  for (const ext of ['jpg', 'png']) {
    const url = `/uploads/product/2026/12/uuid.${ext}`
    assert.equal(getImageVariantUrl(url, 480), `/uploads/product/2026/12/uuid-480.${ext}`)
    assert.equal(
      getImageSrcSet(url),
      IMAGE_VARIANT_WIDTHS.map((w) => `/uploads/product/2026/12/uuid-${w}.${ext} ${w}w`).join(', '),
    )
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