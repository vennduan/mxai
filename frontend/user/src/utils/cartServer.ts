import type { CartItem } from '../stores/cart'
import type { CartMergeItemPayload, CartMergeItemResult } from '../api/cart'
import { normalizeSkuId } from './sku.ts'

// 把 GET /cart 返回的服务端条目映射成前端 CartItem。
// 服务端只返回商品摘要 + 数量 + 单价；SKU 明细 / 库存快照 / 人工表单 schema
// 仍由 refreshCartStockSnapshots（拉商品详情）补齐，这里只保证基础渲染字段齐全。
export const mapServerCartItem = (raw: any): CartItem | null => {
  if (!raw || typeof raw !== 'object') return null
  const productId = Math.trunc(Number(raw.product_id))
  if (!Number.isFinite(productId) || productId <= 0) return null
  const product = raw.product && typeof raw.product === 'object' ? raw.product : {}
  const images = Array.isArray(product.images) ? product.images : []
  const quantity = Math.max(1, Math.trunc(Number(raw.quantity) || 1))
  const priceAmount = String(raw.original_price ?? product.price_amount ?? '0.00')
  return {
    productId,
    skuId: normalizeSkuId(raw.sku_id),
    slug: String(product.slug || ''),
    title: product.title ?? {},
    priceAmount,
    image: images.length > 0 ? String(images[0]) : '',
    quantity,
    purchaseType: product.purchase_type,
    fulfillmentType: String(raw.fulfillment_type || product.fulfillment_type || ''),
    minPurchaseQuantity: normalizeLimit(product.min_purchase_quantity),
    maxPurchaseQuantity: normalizeLimit(product.max_purchase_quantity),
  }
}

const normalizeLimit = (value: unknown): number | undefined => {
  const numberValue = Number(value)
  if (!Number.isFinite(numberValue)) return undefined
  const integerValue = Math.floor(numberValue)
  if (integerValue <= 0) return undefined
  return integerValue
}

const cartItemKey = (productId: unknown, skuId: unknown) =>
  `${Math.trunc(Number(productId) || 0)}:${normalizeSkuId(skuId)}`

// 构造合并请求：只取服务端需要的三元组。
export const buildMergePayload = (items: CartItem[]): CartMergeItemPayload[] =>
  (Array.isArray(items) ? items : [])
    .filter((item) => Number(item?.productId) > 0 && Math.trunc(Number(item?.quantity)) > 0)
    .map((item) => ({
      product_id: Math.trunc(Number(item.productId)),
      sku_id: normalizeSkuId(item.skuId) || undefined,
      quantity: Math.trunc(Number(item.quantity)),
    }))

// 根据合并结果筛出「仍应保留在本地」的条目：
// 服务端 status=merged 的条目已并入服务端，不再保留；
// status=skipped（下架 / 库存不足 / 非法）的条目继续留在本地，避免静默丢失。
export const remainingLocalItemsAfterMerge = (
  localItems: CartItem[],
  results: CartMergeItemResult[],
): CartItem[] => {
  const mergedKeys = new Set<string>()
  for (const result of Array.isArray(results) ? results : []) {
    if (result?.status === 'merged') {
      mergedKeys.add(cartItemKey(result.product_id, result.sku_id))
    }
  }
  return (Array.isArray(localItems) ? localItems : []).filter(
    (item) => !mergedKeys.has(cartItemKey(item.productId, item.skuId)),
  )
}
