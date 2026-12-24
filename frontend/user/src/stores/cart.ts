import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { toast } from '../composables/useToast.ts'
import { mapServerCartItem, buildMergePayload, remainingLocalItemsAfterMerge } from '../utils/cartServer.ts'

// 服务端接口 / i18n 走动态 import：这两个模块间接依赖 Vite 构建期能力（裸 JSON、目录导入、
// import.meta.env），静态引入会让 stores/cart 无法被 Node 测试直接 import。
type CartAPIModule = typeof import('../api/cart')
let cartAPIModulePromise: Promise<CartAPIModule> | null = null
const loadCartAPI = () => (cartAPIModulePromise ??= import('../api/cart.ts'))

const resolveSyncErrorMessage = async (error: any): Promise<string> => {
    if (error && typeof error.message === 'string' && error.message) return error.message
    try {
        const { t } = await import('../api/client.ts')
        return t('cart.syncFailed')
    } catch {
        return 'cart sync failed'
    }
}

export interface CartItem {
    productId: number
    skuId?: number
    skuCode?: string
    skuSpecValues?: Record<string, any>
    skuManualStockTotal?: number
    skuManualStockLocked?: number
    skuManualStockSold?: number
    skuAutoStockAvailable?: number
    skuUpstreamStock?: number
    skuStockStatus?: string
    skuStockDisplayMode?: string
    skuStockDisplay?: string
    skuStockRangeMin?: number
    skuStockRangeMax?: number
    skuStockQuantityHidden?: boolean
    skuStockEnforced?: boolean
    skuStockSnapshotAt?: string
    slug: string
    title: any
    priceAmount: string
    wholesalePrices?: Array<{ sku_id?: number; sku_code?: string; min_quantity: number; unit_price: string | number }>
    image?: string
    quantity: number
    minPurchaseQuantity?: number
    maxPurchaseQuantity?: number
    purchaseType?: string
    fulfillmentType?: string
    manualFormSchema?: any
    paymentChannelIds?: number[]
}

const normalizeSkuId = (value: unknown) => {
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return 0
    const integerValue = Math.trunc(numberValue)
    return integerValue > 0 ? integerValue : 0
}

const cartIdentity = (item: Pick<CartItem, 'productId' | 'skuId'>) => `${item.productId}:${normalizeSkuId(item.skuId)}`

const normalizeOptionalStockNumber = (value: unknown, allowUnlimited = false): number | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return undefined
    const integerValue = Math.floor(numberValue)
    if (allowUnlimited && integerValue === -1) return -1
    return Math.max(integerValue, 0)
}

const normalizeOptionalBoolean = (value: unknown): boolean | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    return Boolean(value)
}

const normalizeOptionalString = (value: unknown): string | undefined => {
    if (value === undefined || value === null) return undefined
    const text = String(value).trim()
    return text || undefined
}

const normalizeOptionalLimitNumber = (value: unknown): number | undefined => {
    if (value === undefined || value === null || value === '') return undefined
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return undefined
    const integerValue = Math.floor(numberValue)
    if (integerValue <= 0) return undefined
    return integerValue
}

// 兜底将数量收敛到 [min, max] 区间，确保 store 内数据始终合法。
// UI 层（ProductDetail / Cart 等）应在调用前根据 min/max 给用户提示，避免出现"数量被静默抬升"的体验。
const clampCartQuantity = (quantity: number, maxPurchaseQuantity?: number, minPurchaseQuantity?: number) => {
    const lowerBound = minPurchaseQuantity && minPurchaseQuantity > 0 ? minPurchaseQuantity : 1
    const normalizedQuantity = Math.max(lowerBound, Math.floor(Number(quantity) || lowerBound))
    if (!maxPurchaseQuantity || maxPurchaseQuantity <= 0) {
        return normalizedQuantity
    }
    return Math.min(normalizedQuantity, maxPurchaseQuantity)
}

const loadCartItems = (): CartItem[] => {
    const raw = localStorage.getItem('cart_items')
    if (!raw) return []
    try {
        const parsed = JSON.parse(raw)
        if (!Array.isArray(parsed)) return []
        return parsed
            .map((item) => {
                if (!item || typeof item !== 'object') return null
                const row = item as any
                const productId = Number(row.productId)
                if (!Number.isFinite(productId) || productId <= 0) return null
                return {
                    ...(item as CartItem),
                    productId: Math.trunc(productId),
                    skuId: normalizeSkuId(row.skuId),
                    skuManualStockTotal: normalizeOptionalStockNumber(row.skuManualStockTotal ?? row.sku_manual_stock_total, true),
                    skuManualStockLocked: normalizeOptionalStockNumber(row.skuManualStockLocked ?? row.sku_manual_stock_locked),
                    skuManualStockSold: normalizeOptionalStockNumber(row.skuManualStockSold ?? row.sku_manual_stock_sold),
                    skuAutoStockAvailable: normalizeOptionalStockNumber(row.skuAutoStockAvailable ?? row.sku_auto_stock_available, true),
                    skuUpstreamStock: normalizeOptionalStockNumber(row.skuUpstreamStock ?? row.sku_upstream_stock, true),
                    skuStockStatus: normalizeOptionalString(row.skuStockStatus ?? row.sku_stock_status),
                    skuStockDisplayMode: normalizeOptionalString(row.skuStockDisplayMode ?? row.sku_stock_display_mode),
                    skuStockDisplay: normalizeOptionalString(row.skuStockDisplay ?? row.sku_stock_display),
                    skuStockRangeMin: normalizeOptionalStockNumber(row.skuStockRangeMin ?? row.sku_stock_range_min),
                    skuStockRangeMax: normalizeOptionalStockNumber(row.skuStockRangeMax ?? row.sku_stock_range_max),
                    skuStockQuantityHidden: normalizeOptionalBoolean(row.skuStockQuantityHidden ?? row.sku_stock_quantity_hidden),
                    skuStockEnforced: normalizeOptionalBoolean(row.skuStockEnforced ?? row.sku_stock_enforced),
                    skuStockSnapshotAt: normalizeOptionalString(row.skuStockSnapshotAt ?? row.sku_stock_snapshot_at),
                    minPurchaseQuantity: normalizeOptionalLimitNumber(row.minPurchaseQuantity ?? row.min_purchase_quantity),
                    maxPurchaseQuantity: normalizeOptionalLimitNumber(row.maxPurchaseQuantity ?? row.max_purchase_quantity),
                } as CartItem
            })
            .filter(Boolean) as CartItem[]
    } catch (error) {
        console.error('Failed to parse cart items', error)
        return []
    }
}

const normalizeCartItem = (item: CartItem): CartItem => ({
    ...item,
    productId: Math.trunc(Number(item.productId)),
    skuId: normalizeSkuId(item.skuId),
    skuManualStockTotal: normalizeOptionalStockNumber(item.skuManualStockTotal, true),
    skuManualStockLocked: normalizeOptionalStockNumber(item.skuManualStockLocked),
    skuManualStockSold: normalizeOptionalStockNumber(item.skuManualStockSold),
    skuAutoStockAvailable: normalizeOptionalStockNumber(item.skuAutoStockAvailable, true),
    skuUpstreamStock: normalizeOptionalStockNumber(item.skuUpstreamStock, true),
    skuStockStatus: normalizeOptionalString(item.skuStockStatus),
    skuStockDisplayMode: normalizeOptionalString(item.skuStockDisplayMode),
    skuStockDisplay: normalizeOptionalString(item.skuStockDisplay),
    skuStockRangeMin: normalizeOptionalStockNumber(item.skuStockRangeMin),
    skuStockRangeMax: normalizeOptionalStockNumber(item.skuStockRangeMax),
    skuStockQuantityHidden: normalizeOptionalBoolean(item.skuStockQuantityHidden),
    skuStockEnforced: normalizeOptionalBoolean(item.skuStockEnforced),
    skuStockSnapshotAt: normalizeOptionalString(item.skuStockSnapshotAt) || new Date().toISOString(),
    minPurchaseQuantity: normalizeOptionalLimitNumber(item.minPurchaseQuantity),
    maxPurchaseQuantity: normalizeOptionalLimitNumber(item.maxPurchaseQuantity),
})

// 把新条目的商品/规格/库存快照写进已有条目，数量由调用方决定。
const copyCartItemFields = (target: CartItem, source: CartItem) => {
    target.slug = source.slug
    target.title = source.title
    target.priceAmount = source.priceAmount
    target.wholesalePrices = source.wholesalePrices
    target.image = source.image
    target.minPurchaseQuantity = source.minPurchaseQuantity
    target.maxPurchaseQuantity = source.maxPurchaseQuantity
    target.purchaseType = source.purchaseType
    target.fulfillmentType = source.fulfillmentType
    target.manualFormSchema = source.manualFormSchema
    target.skuId = source.skuId
    target.skuCode = source.skuCode
    target.skuSpecValues = source.skuSpecValues
    target.skuManualStockTotal = source.skuManualStockTotal
    target.skuManualStockLocked = source.skuManualStockLocked
    target.skuManualStockSold = source.skuManualStockSold
    target.skuAutoStockAvailable = source.skuAutoStockAvailable
    target.skuUpstreamStock = source.skuUpstreamStock
    target.skuStockStatus = source.skuStockStatus
    target.skuStockDisplayMode = source.skuStockDisplayMode
    target.skuStockDisplay = source.skuStockDisplay
    target.skuStockRangeMin = source.skuStockRangeMin
    target.skuStockRangeMax = source.skuStockRangeMax
    target.skuStockQuantityHidden = source.skuStockQuantityHidden
    target.skuStockEnforced = source.skuStockEnforced
    target.skuStockSnapshotAt = source.skuStockSnapshotAt
}

export const useCartStore = defineStore('cart', () => {
    const items = ref<CartItem[]>(loadCartItems())

    const totalItems = computed(() => items.value.reduce((sum, item) => sum + item.quantity, 0))

    // 是否已从服务端拉过一次；首次加购前先同步，避免用空内存覆盖服务端既有数量。
    let serverHydrated = false

    // 登录用户购物车以服务端为准（按用户维度持久化）；游客仍走 localStorage。
    // 这里直接读 token，避免 cart store 反向依赖 userAuth store 造成循环 import。
    const isServerMode = () => {
        try {
            return !!localStorage.getItem('user_token')
        } catch {
            return false
        }
    }

    // localStorage 仅作为游客购物车的数据源；登录用户以服务端为准，不写本地镜像，
    // 避免 token 失效退回游客态时把服务端购物车当游客车重复合并。
    const persist = () => {
        if (isServerMode()) return
        localStorage.setItem('cart_items', JSON.stringify(items.value))
    }

    // 合并流程里需要把「合并被跳过、仍留在本地」的条目写回 localStorage（游客遗留），
    // 这一步与登录态无关，单独直写。
    const writeRemainingLocal = (remaining: CartItem[]) => {
        if (remaining.length === 0) {
            localStorage.removeItem('cart_items')
        } else {
            localStorage.setItem('cart_items', JSON.stringify(remaining))
        }
    }

    const upsertLocal = (normalized: CartItem, quantity: number) => {
        const identity = cartIdentity(normalized)
        const existing = items.value.find((entry) => cartIdentity(entry) === identity)
        if (existing) {
            copyCartItemFields(existing, normalized)
            existing.quantity = quantity
        } else {
            items.value.push({ ...normalized, quantity })
        }
        persist()
    }

    // 加购：登录用户先落服务端（服务端做库存校验），通过后再落本地；游客直接落本地。
    const addItem = async (item: CartItem, quantity = 1): Promise<boolean> => {
        const normalizedItem = normalizeCartItem(item)
        const identity = cartIdentity(normalizedItem)
        const delta = Math.trunc(Number(quantity) || 1)

        if (isServerMode()) {
            if (!serverHydrated) await syncFromServer()
            // existing 必须在 syncFromServer 之后重新取：同步会以服务端数据重建 items，
            // 若沿用同步前的本地快照（登录态通常为空），targetQty 会退化成 delta 并覆盖服务端既有数量。
            const existing = items.value.find((entry) => cartIdentity(entry) === identity)
            const targetQty = clampCartQuantity(
                (existing?.quantity || 0) + delta,
                normalizedItem.maxPurchaseQuantity,
                normalizedItem.minPurchaseQuantity,
            )
            try {
                const { cartAPI } = await loadCartAPI()
                await cartAPI.upsertItem({
                    product_id: normalizedItem.productId,
                    sku_id: normalizeSkuId(normalizedItem.skuId) || undefined,
                    quantity: targetQty,
                    fulfillment_type: normalizedItem.fulfillmentType || undefined,
                })
            } catch (error: any) {
                toast.error(await resolveSyncErrorMessage(error))
                return false
            }
            upsertLocal(normalizedItem, targetQty)
            return true
        }

        const existing = items.value.find((entry) => cartIdentity(entry) === identity)
        const qty = clampCartQuantity(delta, normalizedItem.maxPurchaseQuantity, normalizedItem.minPurchaseQuantity)
        const nextQty = clampCartQuantity(
            (existing?.quantity || 0) + qty,
            normalizedItem.maxPurchaseQuantity,
            normalizedItem.minPurchaseQuantity,
        )
        upsertLocal(normalizedItem, nextQty)
        return true
    }

    const updateQuantity = async (productId: number, quantity: number, skuId?: number) => {
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        const target = items.value.find((entry) => cartIdentity(entry) === identity)
        if (!target) return
        const qty = clampCartQuantity(quantity, target.maxPurchaseQuantity, target.minPurchaseQuantity)

        if (isServerMode()) {
            try {
                const { cartAPI } = await loadCartAPI()
                await cartAPI.upsertItem({
                    product_id: target.productId,
                    sku_id: normalizeSkuId(target.skuId) || undefined,
                    quantity: qty,
                    fulfillment_type: target.fulfillmentType || undefined,
                })
            } catch (error: any) {
                toast.error(await resolveSyncErrorMessage(error))
                void syncFromServer()
                return
            }
        }
        target.quantity = qty
        persist()
    }

    // patchItem 只做本地快照补齐（价格/库存/表单 schema），不写服务端。
    const patchItem = (productId: number, skuId: number | undefined, patch: Partial<CartItem>) => {
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        const target = items.value.find((entry) => cartIdentity(entry) === identity)
        if (!target) return
        Object.assign(target, patch)
        target.productId = Math.trunc(Number(target.productId))
        target.skuId = normalizeSkuId(target.skuId)
        target.skuManualStockTotal = normalizeOptionalStockNumber(target.skuManualStockTotal, true)
        target.skuManualStockLocked = normalizeOptionalStockNumber(target.skuManualStockLocked)
        target.skuManualStockSold = normalizeOptionalStockNumber(target.skuManualStockSold)
        target.skuAutoStockAvailable = normalizeOptionalStockNumber(target.skuAutoStockAvailable, true)
        target.skuUpstreamStock = normalizeOptionalStockNumber(target.skuUpstreamStock, true)
        target.skuStockStatus = normalizeOptionalString(target.skuStockStatus)
        target.skuStockDisplayMode = normalizeOptionalString(target.skuStockDisplayMode)
        target.skuStockDisplay = normalizeOptionalString(target.skuStockDisplay)
        target.skuStockRangeMin = normalizeOptionalStockNumber(target.skuStockRangeMin)
        target.skuStockRangeMax = normalizeOptionalStockNumber(target.skuStockRangeMax)
        target.skuStockQuantityHidden = normalizeOptionalBoolean(target.skuStockQuantityHidden)
        target.skuStockEnforced = normalizeOptionalBoolean(target.skuStockEnforced)
        target.skuStockSnapshotAt = normalizeOptionalString(target.skuStockSnapshotAt)
        target.minPurchaseQuantity = normalizeOptionalLimitNumber(target.minPurchaseQuantity)
        target.maxPurchaseQuantity = normalizeOptionalLimitNumber(target.maxPurchaseQuantity)
        persist()
    }

    const removeItem = async (productId: number, skuId?: number) => {
        const identity = `${Math.trunc(Number(productId))}:${normalizeSkuId(skuId)}`
        if (isServerMode()) {
            try {
                const { cartAPI } = await loadCartAPI()
                await cartAPI.deleteItem(Math.trunc(Number(productId)), normalizeSkuId(skuId) || undefined)
            } catch (error: any) {
                toast.error(await resolveSyncErrorMessage(error))
                void syncFromServer()
                return
            }
        }
        items.value = items.value.filter((entry) => cartIdentity(entry) !== identity)
        persist()
    }

    const clear = async () => {
        items.value = []
        persist()
        if (isServerMode()) {
            try {
                const { cartAPI } = await loadCartAPI()
                await cartAPI.clear()
            } catch (error: any) {
                toast.error(await resolveSyncErrorMessage(error))
                void syncFromServer()
            }
        }
    }

    // 以服务端购物车为准重建本地缓存；拉取失败时保留本地，避免阻塞页面。
    const syncFromServer = async () => {
        if (!isServerMode()) return
        try {
            const { cartAPI } = await loadCartAPI()
            const response = await cartAPI.getCart()
            const remoteRaw = response?.data?.data?.items
            const remote = Array.isArray(remoteRaw) ? remoteRaw : []
            const mapped: CartItem[] = []
            for (const raw of remote) {
                const item = mapServerCartItem(raw)
                if (!item) continue
                const localExisting = items.value.find((entry) => cartIdentity(entry) === cartIdentity(item))
                if (localExisting) {
                    mapped.push({
                        ...localExisting,
                        quantity: item.quantity,
                        priceAmount: item.priceAmount || localExisting.priceAmount,
                        slug: item.slug || localExisting.slug,
                        image: localExisting.image || item.image,
                        title: localExisting.title ?? item.title,
                    })
                } else {
                    mapped.push(item)
                }
            }
            items.value = mapped
            serverHydrated = true
            persist()
        } catch {
            // 保留本地缓存
        }
    }

    // 登录成功后把登录前游客 localStorage 购物车一次性合并进服务端。
    // 合并成功才清掉已并入的本地条目；合并失败不阻塞登录、不清本地。
    const mergeGuestCartIntoServer = async () => {
        if (!isServerMode()) return
        const localItems = loadCartItems()
        if (localItems.length === 0) {
            await syncFromServer()
            return
        }
        try {
            const payload = buildMergePayload(localItems)
            const cartAPI = payload.length > 0 ? (await loadCartAPI()).cartAPI : null
            const response = payload.length > 0 && cartAPI ? await cartAPI.merge(payload) : null
            const resultsRaw = response?.data?.data?.results
            const remaining = remainingLocalItemsAfterMerge(localItems, Array.isArray(resultsRaw) ? resultsRaw : [])

            items.value = remaining
            writeRemainingLocal(remaining)
            await syncFromServer()
            // 服务端没有、但合并被跳过（下架 / 库存不足）的条目继续留在本地，避免静默丢失。
            const presentKeys = new Set(items.value.map((entry) => cartIdentity(entry)))
            let appended = false
            for (const rem of remaining) {
                if (!presentKeys.has(cartIdentity(rem))) {
                    items.value.push(rem)
                    presentKeys.add(cartIdentity(rem))
                    appended = true
                }
            }
            if (appended) writeRemainingLocal(remaining)
        } catch (error) {
            console.warn('[cart] merge local cart into server failed', error)
        }
    }

    // 退出登录时清掉本地缓存：商品已存在服务端，避免同一浏览器换账号时把上一个账号的购物车带过去。
    const resetLocalCart = () => {
        items.value = []
        localStorage.removeItem('cart_items')
    }

    const init = async () => {
        await syncFromServer()
    }

    return {
        items,
        totalItems,
        addItem,
        updateQuantity,
        patchItem,
        removeItem,
        clear,
        syncFromServer,
        mergeGuestCartIntoServer,
        resetLocalCart,
        init,
    }
})
