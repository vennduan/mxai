/**
 * 商品列表的加载状态机与视图分支。
 *
 * 抽成纯函数是为了能被单元测试直接驱动：之前「加载失败但保留旧列表」的 bug
 * 正是 request 失败后 products 没清空，模板里 `products.length` 分支先命中，
 * 于是第 2 页请求失败时页面继续显示第 1 页、且没有任何报错。
 *
 * 约定（四个模板必须按此顺序分支，顺序错了会被 productListViewOrder 测试抓住）：
 *   loading → load-failed → products → empty
 */

export type ProductListViewState = 'loading' | 'load-failed' | 'products' | 'empty'

export interface ProductListLoadState<T> {
  loading: boolean
  loadFailed: boolean
  products: T[]
}

export function createProductListLoadState<T>(): ProductListLoadState<T> {
  return { loading: true, loadFailed: false, products: [] }
}

/** 请求成功：替换列表并清除失败标记。 */
export function applyProductListSuccess<T>(
  _state: ProductListLoadState<T>,
  products: T[],
): ProductListLoadState<T> {
  return { loading: false, loadFailed: false, products }
}

/**
 * 请求失败：清空列表并置失败标记。
 *
 * 必须清空 products —— 否则失败态会被模板的 `products.length` 分支吞掉，
 * 页面会把上一页的旧数据当成当前结果展示。
 */
export function applyProductListFailure<T>(
  _state: ProductListLoadState<T>,
): ProductListLoadState<T> {
  return { loading: false, loadFailed: true, products: [] }
}

/** 把三个状态量收敛成唯一视图分支，顺序即优先级。 */
export function resolveProductListView(input: {
  loading: boolean
  loadFailed: boolean
  productCount: number
}): ProductListViewState {
  if (input.loading) return 'loading'
  if (input.loadFailed) return 'load-failed'
  if (input.productCount > 0) return 'products'
  return 'empty'
}