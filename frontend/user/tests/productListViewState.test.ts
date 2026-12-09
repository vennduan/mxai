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
  // 按「指令链」分组检查：
  //   Vue 的 v-else-if 链可以由 v-if 开头，所以失败分支既可能是 v-if 也可能是 v-else-if
  //   （views/Home.vue:314 就是 v-if="featuredLoadFailed"）。
  //   一个文件里可能存在多条独立链（列表模式一组、卡片模式一组），必须逐链检查，
  //   只取第一个匹配会让第二组的状态完全不被覆盖。
  const directive = /v-(else-)?if="([^"]*)"/gi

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

    // 切分成指令链：v-if 开新链，v-else-if 续链。
    const chains: Array<Array<{ index: number; expr: string }>> = []
    for (const match of template.matchAll(directive)) {
      const node = { index: match.index!, expr: match[2].toLowerCase() }
      if (match[1]) {
        assert.ok(chains.length > 0, `${file}: v-else-if without a preceding v-if`)
        chains[chains.length - 1].push(node)
      } else {
        chains.push([node])
      }
    }
    assert.ok(chains.length > 0, `${file}: no v-if directive found in template`)

    const isFailed = (expr: string) => expr.includes('loadfailed')
    const isData = (expr: string) => /products\.length|listproductgroups\.length/.test(expr)

    for (const [chainIndex, chain] of chains.entries()) {
      const dataNodes = chain.filter((node) => isData(node.expr))
      if (dataNodes.length === 0) continue

      dataNodes.forEach((dataNode) => {
        const failedBefore = chain.filter((node) => node.index < dataNode.index && isFailed(node.expr))
        assert.ok(
          failedBefore.length > 0,
          `${file}: chain #${chainIndex + 1} data branch "${dataNode.expr}" at ${dataNode.index} has no loadFailed branch before it`,
        )
      })

      const failedNodes = chain.filter((node) => isFailed(node.expr))
      failedNodes.forEach((failedNode) => {
        const dataAfter = dataNodes.filter((node) => node.index > failedNode.index)
        assert.ok(
          dataAfter.length > 0,
          `${file}: chain #${chainIndex + 1} loadFailed branch "${failedNode.expr}" at ${failedNode.index} has no data branch after it`,
        )
      })
    }
  }
})
