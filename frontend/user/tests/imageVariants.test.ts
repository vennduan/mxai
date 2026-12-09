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
test('jpg/png 推导出三档 srcset', () => {
  for (const ext of ['jpg', 'png']) {
    const url = `/uploads/product/2026/12/uuid.${ext}`
    assert.equal(getImageVariantUrl(url, 480), `/uploads/product/2026/12/uuid-480.${ext}`)
    assert.equal(
      getImageSrcSet(url),
      IMAGE_VARIANT_WIDTHS.map((w) => `/uploads/product/2026/12/uuid-${w}.${ext} ${w}w`).join(', '),
    )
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