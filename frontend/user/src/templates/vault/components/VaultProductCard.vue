<template>
  <RouterLink :to="`/products/${product.slug}`" class="mx-panel mx-panel-hover flex h-full flex-col gap-2.5 rounded-md border border-border bg-card p-3 text-left" :class="{ 'opacity-[0.74]': soldOut }">
    <div class="flex flex-col items-stretch gap-[11px]">
      <span
        class="relative grid h-[152px] w-full flex-none place-items-center overflow-hidden rounded-sm border border-border will-change-transform after:absolute after:inset-0 after:bg-[radial-gradient(130%_80%_at_78%_14%,var(--sheen),transparent_56%)]"
        :class="coverClass"
      >
        <img v-if="coverImage" :src="coverImage" :srcset="variantSrcSet || undefined" sizes="(min-width: 1280px) 247px, (min-width: 768px) 237px, (min-width: 600px) 255px, 78vw" :alt="title" loading="lazy" class="absolute inset-0 h-full w-full object-cover" @error="handleImageError" />
        <Package v-else class="relative z-[1] h-[58px] w-[58px] text-white" />
        <!-- 商家标签浮层 -->
        <div v-if="!soldOut && product.tags && product.tags.length" class="absolute right-1.5 top-1.5 z-[3] flex max-w-[80%] flex-wrap justify-end gap-1">
          <span v-for="(tag, i) in product.tags.slice(0, 2)" :key="i" class="inline-flex max-w-full items-center truncate rounded-sm border border-white/25 bg-black/65 px-2 py-0.5 font-mono text-[10.5px] text-white backdrop-blur-sm">{{ tag }}</span>
        </div>
      </span>
      <div class="flex min-w-0 flex-col gap-0.5 px-1">
        <span v-if="categoryName" class="mx-label-dim truncate">{{ categoryName }}</span>
        <h3 class="line-clamp-2 text-base font-bold leading-[1.3]">{{ title }}</h3>
      </div>
    </div>

    <!-- 属性徽章：交付方式 · 购买类型 · 库存 -->
    <div class="mx-1 flex flex-wrap items-center gap-1.5">
      <Badge variant="info" size="sm">
        <component :is="product.fulfillment_type === 'auto' ? Zap : Pencil" class="h-3 w-3" />
        {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
      </Badge>
      <Badge :variant="product.purchase_type === 'guest' ? 'warning' : 'neutral'" size="sm">
        <component :is="product.purchase_type === 'guest' ? UserPlus : Lock" class="h-3 w-3" />
        {{ getPurchaseTypeLabel(product.purchase_type) }}
      </Badge>
      <Badge :variant="stockPill.variant" size="sm">
        <component :is="stockPill.icon" class="h-3 w-3" />
        {{ stockPill.label }}
      </Badge>
    </div>

    <div class="mt-auto flex items-end justify-between gap-2 px-1">
      <div class="flex min-w-0 flex-col gap-1">
        <div class="flex flex-wrap items-baseline gap-x-1.5">
          <template v-if="exclusivePrice !== null">
            <span class="mx-stat-value text-xl font-extrabold text-warning">{{ formatPrice(exclusivePrice, siteCurrency) }}</span>
            <span class="text-sm font-semibold text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
          </template>
          <template v-else-if="promo">
            <span class="mx-stat-value text-xl font-extrabold text-primary">{{ formatPrice(getPromotionPriceAmount(product), siteCurrency) }}</span>
            <span class="text-sm font-semibold text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
          </template>
          <span v-else class="mx-stat-value text-xl font-extrabold text-foreground">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
        </div>
        <Badge v-if="priceSignal" :variant="priceSignal.variant" size="sm" class="w-fit">{{ priceSignal.label }}</Badge>
      </div>
      <span v-if="soldOut" class="inline-flex flex-none items-center rounded-sm border border-border px-3.5 py-1.5 font-mono text-[12px] uppercase tracking-[0.1em] text-muted-foreground" aria-disabled="true">{{ t('products.stockStatus.outOfStock') }}</span>
      <button
        v-else
        type="button"
        class="mx-action btn-press inline-flex flex-none items-center gap-1.5 rounded-md bg-primary px-3.5 py-1.5 text-[13px] font-bold text-primary-foreground transition hover:bg-primary/85"
        :aria-label="t('products.quickBuyAria')"
        @click.prevent.stop="$emit('quickBuy', product)"
      >
        <Zap class="h-3.5 w-3.5" />
        {{ t('products.quickBuy') }}
      </button>
    </div>
  </RouterLink>
</template>

<script setup lang="ts">
import { computed, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { AlarmClock, Lock, Package, Pencil, UserPlus, XCircle, Zap } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { getFirstImageUrl, getImageSrcSet, getImageUrl } from '../../../utils/image'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'

const props = withDefaults(defineProps<{ product: any; index?: number }>(), { index: 0 })

defineEmits<{ quickBuy: [product: any] }>()

const { t } = useI18n()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const {
  getStockStatusLabel, getPurchaseTypeLabel, getFulfillmentTypeLabel,
  isSoldOut, hasPromotionPrice, getPromotionPriceAmount, hasWholesalePrices, hasPromotionRules, getCardExclusivePrice,
} = useProductLabels()

// 封面渐变：五个色位收敛为同一对中性文本令牌（保留数组结构，index%5 取值不变）
const covers = [
  'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]',
  'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]',
  'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]',
  'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]',
  'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]',
]
const coverClass = computed(() => covers[(props.index ?? 0) % covers.length])

const title = computed(() => getLocalizedText(props.product?.title))
const categoryName = computed(() => getLocalizedText(props.product?.category?.name))
const soldOut = computed(() => isSoldOut(props.product))
const promo = computed(() => hasPromotionPrice(props.product))
const exclusivePrice = computed(() => getCardExclusivePrice(props.product))

const imageErrored = ref(false)
// 档位缺失（老图只有原图 / 分类图标）时 srcset 会 404，失败一次后回落到原图。
const variantFailed = ref(false)

// 切换商品（列表复用组件）时重置失败标记，否则沿用上一张图的降级状态。
watch(() => props.product?.id, () => {
  imageErrored.value = false
  variantFailed.value = false
})
const coverImage = computed(() => {
  if (imageErrored.value) return ''
  const primary = getFirstImageUrl(props.product?.images)
  if (primary) return primary
  const icon = props.product?.category?.icon
  return icon ? getImageUrl(icon) : ''
})
const variantSrcSet = computed(() => {
  if (variantFailed.value) return ''
  return getImageSrcSet(coverImage.value, props.product?.image_variants)
})
const handleImageError = () => {
  if (variantSrcSet.value) {
    variantFailed.value = true
    return
  }
  imageErrored.value = true
}

const stockPill = computed<{ variant: 'neutral' | 'warning' | 'success'; icon: Component; label: string }>(() => {
  if (soldOut.value) {
    return { variant: 'neutral', icon: XCircle, label: t('products.stockStatus.outOfStock') }
  }
  if (props.product?.stock_status === 'low_stock') {
    return { variant: 'warning', icon: AlarmClock, label: getStockStatusLabel(props.product) }
  }
  return { variant: 'success', icon: Zap, label: getStockStatusLabel(props.product) }
})

// 价签徽章：促销 / 批发 / 活动（择一，对齐 classic 优先级）
const priceSignal = computed<{ variant: 'warning' | 'accent' | 'info'; label: string } | null>(() => {
  if (exclusivePrice.value !== null) return { variant: 'warning', label: t('products.memberPriceTag') }
  if (promo.value) return { variant: 'accent', label: t('products.promotionTag') }
  if (hasWholesalePrices(props.product)) return { variant: 'info', label: t('products.wholesaleTag') }
  if (hasPromotionRules(props.product)) return { variant: 'warning', label: t('products.promotionBadge') }
  return null
})
</script>
