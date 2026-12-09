import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'
import {
  applyProductListFailure,
  applyProductListSuccess,
  createProductListLoadState,
  resolveProductListView,
} from '../src/utils/productListViewState.ts'

const here = dirname(fileURLToPath(import.meta.url))
const src = (relative: string) => readFileSync(resolve(here, '..', relative), 'utf8')

test('商品列表：先成功后失败时显示加载失败（而不是旧列表）', () => {
  // 第 1 页成功
  let state = applyProductListSuccess(createProductListLoadState<string>(), ['page-1-product'])
  assert.equal(resolveProductListView({
    loading: state.loading,
    loadFailed: state.loadFailed,
    productCount: state.products.length,
  }), 'products')

  // 第 2 页失败：必须清空 products，否则模板的数据分支会把旧列表当成当前结果
  state = applyProductListFailure(state)
  assert.deepEqual(state.products, [], 'failure must drop stale products')
  assert.equal(state.loadFailed, true)
  assert.equal(resolveProductListView({
    loading: state.loading,
    loadFailed: state.loadFailed,
    productCount: state.products.length,
  }), 'load-failed', 'stale list must not win over the failure state')

  // 上面若只验工具函数，改前也会通过（迁移函数当时还不存在）。
  // 真正要证明的是生产代码走了这条迁移——否则页面仍会命中数据分支。
  const source = src('src/composables/useProductList.ts')
  const catchIndex = source.indexOf('} catch (error) {')
  assert.notEqual(catchIndex, -1, 'useProductList: catch branch not found')
  const catchBody = source.slice(catchIndex, source.indexOf('} finally', catchIndex))
  const delegates = /applyProductListFailure\(/.test(catchBody)
  const clearsInline =
    /products\.value\s*=\s*\[\]/.test(catchBody) && /loadFailed\.value\s*=\s*true/.test(catchBody)
  assert.ok(
    delegates || clearsInline,
    'useProductList failure branch must clear products (delegate or inline) so the view resolves to load-failed',
  )
})

test('商品列表：筛选后无结果进入空态，不是加载失败', () => {
  let state = applyProductListSuccess(createProductListLoadState<string>(), ['page-1-product'])
  // 带筛选条件重新加载，后端正常返回空列表
  state = applyProductListSuccess(state, [])
  assert.equal(state.loadFailed, false)
  assert.equal(resolveProductListView({
    loading: state.loading,
    loadFailed: state.loadFailed,
    productCount: state.products.length,
  }), 'empty')
})

test('商品列表：四个模板的 loadFailed 分支必须先于数据分支', () => {
  for (const file of [
    'src/views/Products.vue',
    'src/templates/vault/Products.vue',
    'src/views/Home.vue',
    'src/templates/vault/Home.vue',
  ]) {
    const source = src(file)

    // 只在模板段内找分支：i18n 文案（如 :title="t('products.loadFailed')"）和
    // script 里的变量名都会匹配裸词，必须限定到 <template>…</template>。
    const templateStart = source.indexOf('<template>')
    const templateEnd = source.lastIndexOf('</template>')
    assert.ok(templateStart !== -1 && templateEnd > templateStart, `${file}: missing <template> section`)
    const template = source.slice(templateStart, templateEnd)

    // 失败分支必须出现在 v-else-if 指令上，匹配的是指令前缀而不是裸词。
    // 变量在不同文件里叫 loadFailed / listLoadFailed / productsLoadFailed，大小写不敏感匹配。
    const failedMatch = /v-else-if="[^"]*loadfailed/i.exec(template)
    assert.ok(failedMatch, `${file}: no v-else-if binding on loadFailed`)

    // 数据分支同样限定为指令：products.length / listProductGroups.length
    const dataMatches = [
      /v-else-if="[^"]*products\.length/i.exec(template),
      /v-else-if="[^"]*listproductgroups\.length/i.exec(template),
    ].filter((match) => match !== null)
    assert.ok(dataMatches.length > 0, `${file}: no v-else-if data branch found`)

    const failedIndex = failedMatch.index
    const firstDataIndex = Math.min(...dataMatches.map((match) => match.index))
    assert.ok(
      failedIndex < firstDataIndex,
      `${file}: loadFailed branch (index ${failedIndex}) must come before the data branch (index ${firstDataIndex})`,
    )
  }
})
