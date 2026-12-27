<template>
  <RouterLink
    :to="`/products/${product.slug}`"
    class="group mx-panel mx-panel-hover flex items-center gap-3 rounded-md border border-border bg-card p-2.5 sm:gap-3.5 sm:p-3"
    :class="{ 'opacity-[0.74]': soldOut }"
  >
    <!-- Thumbnail -->
    <span
      class="relative grid h-14 w-14 flex-none place-items-center overflow-hidden rounded-sm border border-border sm:h-16 sm:w-16"
      :class="coverClass"
    >
      <img v-if="coverImage" :src="coverImage" :srcset="coverSrcSet || undefined" sizes="(min-width: 640px) 64px, 56px" :alt="title" loading="lazy" class="absolute inset-0 h-full w-full object-cover" @error="handleImageError" />
      <Package v-else class="relative z-[1] h-6 w-6 text-white" />
      <span v-if="soldOut" class="absolute inset-0 grid place-items-center bg-black/65 font-mono text-[10px] uppercase tracking-[0.08em] text-white">{{ t('products.stockStatus.outOfStock') }}</span>
    </span>

    <!-- Info -->
    <div class="flex min-w-0 flex-1 flex-col gap-1">
      <div class="flex min-w-0 items-center gap-1.5">
        <span v-if="categoryName" class="mx-label-dim hidden max-w-[88px] flex-none truncate sm:inline">{{ categoryName }}</span>
        <span v-if="categoryName" class="hidden flex-none text-muted-foreground/40 sm:inline">·</span>
        <h3 class="truncate text-sm font-bold text-foreground">{{ title }}</h3>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <Badge :variant="stockPill.variant" size="sm">
          <component :is="stockPill.icon" class="h-3 w-3" />
          {{ stockPill.label }}
        </Badge>
        <Badge variant="info" size="sm">
          <component :is="product.fulfillment_type === 'auto' ? Zap : Pencil" class="h-3 w-3" />
          {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
        </Badge>
        <Badge :variant="product.purchase_type === 'guest' ? 'warning' : 'neutral'" size="sm">
          <component :is="product.purchase_type === 'guest' ? UserPlus : Lock" class="h-3 w-3" />
          {{ getPurchaseTypeLabel(product.purchase_type) }}
        </Badge>
        <Badge v-if="priceSignal" :variant="priceSignal.variant" size="sm">{{ priceSignal.label }}</Badge>
        <template v-if="!soldOut && product.tags && product.tags.length">
          <span v-for="(tag, i) in product.tags.slice(0, 2)" :key="i" class="inline-flex max-w-[120px] items-center truncate rounded-sm border border-border bg-secondary px-2 py-0.5 font-mono text-[10.5px] text-muted-foreground">{{ tag }}</span>
        </template>
      </div>
    </div>

    <!-- Price + actions -->
    <div class="flex flex-none items-center gap-2 sm:gap-3">
      <div class="text-right">
        <template v-if="exclusivePrice !== null">
          <span class="mx-stat-value block text-sm font-extrabold text-warning sm:text-base">{{ formatPrice(exclusivePrice, siteCurrency) }}</span>
          <span class="block text-[11px] font-semibold text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
        </template>
        <template v-else-if="promo">
          <span class="mx-stat-value block text-sm font-extrabold text-primary sm:text-base">{{ formatPrice(getPromotionPriceAmount(product), siteCurrency) }}</span>
          <span class="block text-[11px] font-semibold text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
        </template>
        <span v-else class="mx-stat-value block text-sm font-extrabold text-foreground sm:text-base">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
      </div>
      <button
        v-if="!soldOut"
        type="button"
        class="mx-action btn-press grid h-9 w-9 flex-none place-items-center rounded-md bg-primary text-primary-foreground transition hover:bg-primary/85"
        :aria-label="t('products.quickBuyAria')"
        @click.prevent.stop="$emit('quickBuy', product)"
      >
        <ShoppingCart class="h-4 w-4" />
      </button>
      <ChevronRight class="hidden h-4 w-4 flex-none text-muted-foreground transition group-hover:translate-x-0.5 group-hover:text-foreground sm:block" />
    </div>
  </RouterLink>
</template>

<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { AlarmClock, ChevronRight, Lock, Package, Pencil, ShoppingCart, UserPlus, XCircle, Zap } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import { useImageSrcSet } from '../../../composables/useImageSrcSet'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'

const props = withDefaults(defineProps<{ product: any; index?: number }>(), { index: 0 })

defineEmits<{ quickBuy: [product: any] }>()

const { t } = useI18n()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const {
  getStockStatusLabel, getPurchaseTypeLabel, getFulfillmentTypeLabel,
  isSoldOut, hasPromotionPrice, getPromotionPriceAmount, hasWholesalePrices, hasPromotionRules, getCardExclusivePrice,
} = useProductLabels()

// 封面渐变：同上，五个色位收敛为同一对中性文本令牌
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
const coverImage = computed(() => {
  if (imageErrored.value) return ''
  const primary = getFirstImageUrl(props.product?.images)
  if (primary) return primary
  const icon = props.product?.category?.icon
  return icon ? getImageUrl(icon) : ''
})

// 缩略图只有 56/64px：按 DPR 选档位，别让整张原图进列表页。
const { srcSetFor, markFailed } = useImageSrcSet()
const coverSrcSet = computed(() => srcSetFor(coverImage.value, props.product?.image_variants))
// 第一次失败：档位不可用，去掉 srcset 回落原图；原图也失败才换成占位图标。
const handleImageError = () => {
  if (!coverSrcSet.value) {
    imageErrored.value = true
    return
  }
  markFailed(coverImage.value)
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

// 价签徽章：促销 / 批发 / 活动（与卡片模式一致）
const priceSignal = computed<{ variant: 'accent' | 'info' | 'warning'; label: string } | null>(() => {
  if (promo.value) return { variant: 'accent', label: t('products.promotionTag') }
  if (hasWholesalePrices(props.product)) return { variant: 'info', label: t('products.wholesaleTag') }
  if (hasPromotionRules(props.product)) return { variant: 'warning', label: t('products.promotionBadge') }
  return null
})
</script>
