import { userApi } from './client'

export interface CartUpsertPayload {
    product_id: number
    sku_id?: number
    quantity: number
    fulfillment_type?: string
}

export interface CartMergeItemPayload {
    product_id: number
    sku_id?: number
    quantity: number
}

export interface CartMergeItemResult {
    product_id: number
    sku_id: number
    status: 'merged' | 'skipped'
    reason?: string
    quantity: number
}

// 服务端购物车接口（仅登录用户）。
// 游客仍走 localStorage，不发这些请求。
export const cartAPI = {
    getCart: () => userApi.get('/cart'),
    upsertItem: (payload: CartUpsertPayload) => userApi.post('/cart/items', payload),
    deleteItem: (productId: number, skuId?: number) =>
        userApi.delete(`/cart/items/${productId}`, { params: { sku_id: skuId ?? 0 } }),
    clear: () => userApi.delete('/cart'),
    merge: (items: CartMergeItemPayload[]) => userApi.post('/cart/merge', { items }),
}
