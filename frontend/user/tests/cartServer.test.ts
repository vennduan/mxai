import test from 'node:test'
import assert from 'node:assert/strict'
import {
  mapServerCartItem,
  buildMergePayload,
  remainingLocalItemsAfterMerge,
} from '../src/utils/cartServer.ts'

test('mapServerCartItem maps server summary into a renderable cart item', () => {
  const item = mapServerCartItem({
    product_id: 12,
    sku_id: 34,
    quantity: 2,
    fulfillment_type: 'manual',
    unit_price: '9.00',
    original_price: '10.00',
    currency: 'CNY',
    product: {
      slug: 'p-12',
      title: { 'zh-CN': '商品' },
      price_amount: '10.00',
      images: ['/uploads/a.png'],
      purchase_type: 'member',
      min_purchase_quantity: 1,
      max_purchase_quantity: 5,
      fulfillment_type: 'manual',
      is_active: true,
    },
  })
  assert.ok(item)
  assert.equal(item?.productId, 12)
  assert.equal(item?.skuId, 34)
  assert.equal(item?.quantity, 2)
  assert.equal(item?.slug, 'p-12')
  assert.equal(item?.priceAmount, '10.00')
  assert.equal(item?.image, '/uploads/a.png')
  assert.equal(item?.maxPurchaseQuantity, 5)
})

test('mapServerCartItem drops rows without a valid product id', () => {
  assert.equal(mapServerCartItem({ product_id: 0, quantity: 1 }), null)
  assert.equal(mapServerCartItem({ product_id: 'x', quantity: 1 }), null)
  assert.equal(mapServerCartItem(null), null)
})

test('buildMergePayload keeps only valid (product, quantity) rows', () => {
  const payload = buildMergePayload([
    { productId: 1, skuId: 2, slug: 'a', title: {}, priceAmount: '1', quantity: 3 } as any,
    { productId: 0, skuId: 0, slug: 'b', title: {}, priceAmount: '1', quantity: 1 } as any,
    { productId: 4, skuId: undefined, slug: 'c', title: {}, priceAmount: '1', quantity: 0 } as any,
  ])
  assert.deepEqual(payload, [{ product_id: 1, sku_id: 2, quantity: 3 }])
})

test('remainingLocalItemsAfterMerge keeps skipped rows and drops merged rows', () => {
  const local = [
    { productId: 1, skuId: 2, slug: 'a', title: {}, priceAmount: '1', quantity: 3 },
    { productId: 3, skuId: 0, slug: 'b', title: {}, priceAmount: '1', quantity: 1 },
  ] as any
  const remaining = remainingLocalItemsAfterMerge(local, [
    { product_id: 1, sku_id: 2, status: 'merged', quantity: 3 },
    { product_id: 3, sku_id: 0, status: 'skipped', reason: 'stock_insufficient', quantity: 0 },
  ])
  assert.equal(remaining.length, 1)
  assert.equal(remaining[0].productId, 3)
})
