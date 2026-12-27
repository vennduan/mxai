<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-6">
    <!-- Loading -->
    <div v-if="loading" class="grid gap-11 py-2.5 lg:grid-cols-2">
      <div class="h-[380px] rounded-md border border-border bg-[linear-gradient(135deg,#3a3950,var(--ink))] opacity-50"></div>
      <div class="grid content-start gap-4 pt-2">
        <div class="h-7 w-3/5 rounded-sm border border-border bg-card"></div>
        <div class="h-12 w-2/5 rounded-sm border border-border bg-card"></div>
        <div class="h-[120px] rounded-sm border border-border bg-card"></div>
      </div>
    </div>

    <!-- Content -->
    <template v-else-if="product">
      <nav class="flex flex-wrap items-center gap-1.5 py-5 pb-2 font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
        <RouterLink to="/" class="transition-colors hover:text-primary">{{ t('nav.home') }}</RouterLink>
        <ChevronRight class="h-3.5 w-3.5 flex-none" />
        <RouterLink to="/products" class="transition-colors hover:text-primary">{{ t('nav.products') }}</RouterLink>
        <ChevronRight class="h-3.5 w-3.5 flex-none" />
        <span class="max-w-[240px] truncate text-foreground">{{ getLocalizedText(product.title) }}</span>
      </nav>

      <section class="grid gap-11 py-2.5 lg:grid-cols-2">
        <!-- 图区 -->
        <div>
          <div class="relative grid h-[380px] place-items-center overflow-hidden rounded-md border border-border" :class="images.length ? '' : 'bg-[linear-gradient(135deg,var(--ui-text-muted),var(--ui-text-secondary))]'">
            <img v-if="currentImage" :src="detailImageSrc" :srcset="detailSrcSet || undefined" sizes="(min-width: 1280px) 542px, (min-width: 1024px) 47vw, (min-width: 640px) 91vw, 84vw" :alt="getLocalizedText(product.title)" class="absolute inset-0 h-full w-full object-cover" @error="onDetailImageError" />
            <Package v-else class="h-[110px] w-[110px] text-white/95" />
          </div>
          <div v-if="images.length > 1" class="mt-3.5 flex flex-wrap gap-3">
            <button
              v-for="(img, idx) in images"
              :key="idx"
              class="mx-press h-[60px] w-[74px] overflow-hidden rounded-sm border bg-secondary transition-colors"
              :class="img === currentImage ? 'border-primary' : 'border-border hover:border-primary/50'"
              @click="currentImage = img"
            >
              <img :src="img" :srcset="thumbSrcSet(img) || undefined" sizes="74px" :alt="`${idx + 1}`" loading="lazy" class="h-full w-full object-cover" @error="markFailed(img)" />
            </button>
          </div>
        </div>

        <!-- 购买区 -->
        <div>
          <span v-if="categoryName" class="mx-label-dim block truncate">{{ categoryName }}</span>
          <h1 class="mb-3 mt-2 text-[32px] font-extrabold tracking-[-0.025em]">{{ getLocalizedText(product.title) }}</h1>

          <div class="mb-1.5 flex flex-wrap gap-2">
            <Badge :variant="stockBadgeVariant" size="sm">{{ getStockStatusLabel(product) }}</Badge>
            <Badge variant="info" size="sm">
              <component :is="product.fulfillment_type === 'auto' ? Zap : Pencil" class="h-3.5 w-3.5" />
              {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
            </Badge>
            <Badge :variant="product.purchase_type === 'guest' ? 'warning' : 'neutral'" size="sm">
              <component :is="product.purchase_type === 'guest' ? UserPlus : Lock" class="h-3.5 w-3.5" />
              {{ getPurchaseTypeLabel(product.purchase_type) }}
            </Badge>
          </div>

          <div v-if="product.tags && product.tags.length" class="mb-1 flex flex-wrap gap-1.5">
            <span v-for="(tag, i) in product.tags" :key="i" class="inline-flex items-center rounded-sm border border-border bg-secondary px-2.5 py-1 font-mono text-[11.5px] text-muted-foreground">{{ tag }}</span>
          </div>

          <!-- 价格 -->
          <div class="my-5 border-b pb-5">
            <div class="mb-2.5 flex flex-wrap items-center gap-2">
              <span class="mx-label-dim">{{ t('products.price') }}</span>
              <Badge v-if="(selectedSku && hasSkuPromotionPrice(selectedSku)) || (!selectedSku && hasPromotionPrice(product))" variant="accent" size="sm">{{ t('products.promotionTag') }}</Badge>
              <Badge v-if="showSelectedSkuMemberBadge" variant="warning" size="sm">{{ t('products.memberPriceTag') }}</Badge>
              <Badge v-if="hasSelectedSkuWholesalePrice" variant="info" size="sm">{{ t('products.wholesaleTag') }}</Badge>
            </div>

            <!-- 1. SKU 批发价 -->
            <template v-if="selectedSku && hasSelectedSkuWholesalePrice">
              <div class="flex flex-wrap items-baseline gap-3">
                <span class="mx-stat-value text-[40px] font-extrabold" :class="selectedSkuWholesaleFinalIsMember ? 'text-warning' : 'text-info'">{{ formatPrice(selectedSkuWholesaleFinalPrice!, siteCurrency) }}</span>
                <span class="font-semibold text-muted-foreground line-through">{{ formatPrice(selectedSku.price_amount, siteCurrency) }}</span>
              </div>
              <p class="mt-2 font-mono text-[12.5px] font-semibold" :class="selectedSkuWholesaleFinalIsMember ? 'text-warning' : 'text-info'">
                {{ selectedSkuWholesaleFinalIsMember ? t('products.memberPriceTag') : t('products.wholesaleTag') }} · {{ t('products.saveAmount') }} {{ formatPrice(Number(selectedSku.price_amount) - Number(selectedSkuWholesaleFinalPrice), siteCurrency) }}
              </p>
            </template>
            <!-- 2. SKU 促销价 -->
            <template v-else-if="selectedSku && hasSkuPromotionPrice(selectedSku)">
              <div class="flex flex-wrap items-baseline gap-3">
                <span v-if="selectedSkuPromotionFinalIsMember" class="mx-stat-value text-[40px] font-extrabold text-warning">{{ formatPrice(selectedSkuPromotionFinalPrice!, siteCurrency) }}</span>
                <span v-else class="mx-stat-value text-[40px] font-extrabold text-primary">{{ formatPrice(selectedSkuPromotionPrice!, siteCurrency) }}</span>
                <span class="font-semibold text-muted-foreground line-through">{{ formatPrice(selectedSku.price_amount, siteCurrency) }}</span>
              </div>
              <p v-if="selectedSkuPromotionFinalIsMember" class="mt-2 font-mono text-[12.5px] font-semibold text-warning">{{ t('products.memberPriceTag') }} · {{ t('products.saveAmount') }} {{ formatPrice(Number(selectedSku.price_amount) - Number(selectedSkuPromotionFinalPrice), siteCurrency) }}</p>
              <p v-else class="mt-2 font-mono text-[12.5px] font-semibold text-danger">{{ t('products.saveAmount') }} {{ formatPrice(getSkuPromotionSaveAmount(selectedSku), siteCurrency) }}</p>
            </template>
            <!-- 3. SKU 会员价 -->
            <template v-else-if="selectedSku && hasMemberPrice">
              <div class="flex flex-wrap items-baseline gap-3">
                <span class="mx-stat-value text-[40px] font-extrabold text-warning">{{ formatPrice(selectedSkuMemberPrice!, siteCurrency) }}</span>
                <span class="font-semibold text-muted-foreground line-through">{{ formatPrice(selectedSku.price_amount, siteCurrency) }}</span>
              </div>
              <p class="mt-2 font-mono text-[12.5px] font-semibold text-warning">{{ t('products.memberPriceTag') }} · {{ t('products.saveAmount') }} {{ formatPrice(Number(selectedSku.price_amount) - selectedSkuMemberPrice!, siteCurrency) }}</p>
            </template>
            <!-- 4. SKU 原价 -->
            <div v-else-if="selectedSku" class="flex flex-wrap items-baseline gap-3">
              <span class="mx-stat-value text-[40px] font-extrabold text-primary">{{ formatPrice(selectedSku.price_amount, siteCurrency) }}</span>
            </div>
            <!-- 5. 产品级促销 -->
            <template v-else-if="hasPromotionPrice(product)">
              <div class="flex flex-wrap items-baseline gap-3">
                <span class="mx-stat-value text-[40px] font-extrabold text-primary">{{ formatPrice(getPromotionPriceAmount(product), siteCurrency) }}</span>
                <span class="font-semibold text-muted-foreground line-through">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
              </div>
              <p class="mt-2 font-mono text-[12.5px] font-semibold text-danger">{{ t('products.saveAmount') }} {{ formatPrice(getPromotionSaveAmount(product), siteCurrency) }}</p>
            </template>
            <!-- 6. 产品级原价 -->
            <div v-else class="flex flex-wrap items-baseline gap-3">
              <span class="mx-stat-value text-[40px] font-extrabold text-primary">{{ formatPrice(product.price_amount, siteCurrency) }}</span>
            </div>
          </div>

          <!-- 批发规则 -->
          <div v-if="selectedSkuWholesaleRules.length" class="mb-[18px] rounded-md border border-info/40 bg-info/10 px-[15px] py-3">
            <h4 class="mx-label-dim mb-2 text-info">{{ t('products.wholesaleRulesTitle') }}</h4>
            <div class="flex flex-wrap gap-1.5">
              <span v-for="tier in selectedSkuWholesaleRules" :key="`${tier.sku_id || tier.sku_code || 'all'}-${tier.min_quantity}`" class="inline-flex items-center rounded-sm border border-info/40 bg-card px-2.5 py-1 font-mono text-[12px] font-semibold text-info">{{ formatWholesaleTier(tier) }}</span>
            </div>
          </div>

          <!-- 活动规则 -->
          <div v-if="hasPromotionRules(product)" class="mb-[18px] rounded-md border border-warning/40 bg-warning/10 px-[15px] py-3">
            <h4 class="mx-label-dim mb-2 flex items-center gap-1.5 text-warning"><Tag class="h-[15px] w-[15px]" /> {{ t('products.promotionRulesTitle') }}</h4>
            <ul class="grid gap-1">
              <li v-for="rule in getPromotionRules(product)" :key="rule.id" class="font-mono text-[12.5px] text-warning">{{ formatPromotionRule(rule) }}</li>
            </ul>
          </div>

          <!-- 规格 -->
          <div v-if="activeSkus.length" class="my-5">
            <div class="mx-label-dim mb-2.5">{{ t('productDetail.skuTitle') }}</div>
            <div class="flex flex-wrap gap-2.5">
              <button
                v-for="sku in activeSkus"
                :key="sku.id"
                type="button"
                class="mx-press flex min-w-[86px] flex-col items-start gap-0.5 rounded-sm border px-4 py-2.5 font-mono text-[13px] font-semibold transition-colors"
                :class="[
                  normalizeSkuId(sku.id) === selectedSkuId ? 'border-primary bg-primary/10 text-primary' : 'border-border bg-card text-foreground hover:border-primary/50',
                  !isSkuPurchasable(sku) ? 'cursor-not-allowed opacity-[0.42]' : '',
                ]"
                :disabled="!isSkuPurchasable(sku)"
                @click="selectedSkuId = normalizeSkuId(sku.id)"
              >
                {{ skuDisplayText(sku) }}
                <span class="text-[11px] font-semibold" :class="normalizeSkuId(sku.id) === selectedSkuId ? 'text-primary' : 'text-muted-foreground'">{{ skuStockText(sku) }}</span>
              </button>
            </div>
            <p v-if="requiresSKUSelection" class="mt-2 font-mono text-[12px] text-warning">{{ t('productDetail.skuRequired') }}</p>
          </div>

          <!-- 数量 -->
          <div class="my-5">
            <div class="mx-label-dim mb-2.5">{{ t('productDetail.quantity') }}</div>
            <div class="inline-flex items-center overflow-hidden rounded-sm border border-border">
              <button type="button" class="mx-press grid h-11 w-[42px] place-items-center bg-card text-foreground disabled:opacity-35" :aria-label="t('productDetail.quantity')" :disabled="quantity <= quantityEffectiveMin" @click="quantity = Math.max(quantityEffectiveMin, quantity - 1)"><Minus class="h-[17px] w-[17px]" /></button>
              <input inputmode="numeric" class="h-11 w-[50px] border-x border-border bg-card text-center font-mono text-sm font-bold tabular-nums outline-none" :value="quantity" :aria-label="t('productDetail.quantity')" @change="handleQuantityInput($event)" @keydown.enter.prevent="($event.target as HTMLInputElement)?.blur()" />
              <button type="button" class="mx-press grid h-11 w-[42px] place-items-center bg-card text-foreground disabled:opacity-35" :aria-label="t('productDetail.quantity')" :disabled="quantityEffectiveLimit !== null && quantity >= quantityEffectiveLimit" @click="quantity = quantity + 1"><Plus class="h-[17px] w-[17px]" /></button>
            </div>
          </div>

          <!-- 提示 -->
          <div v-if="cannotPurchaseReason" class="my-3.5 rounded-sm border border-danger/40 bg-danger/10 px-3.5 py-2.5 font-mono text-[12.5px] font-semibold text-danger">{{ cannotPurchaseReason }}</div>
          <div v-if="purchaseWarning" class="my-3.5 rounded-sm border border-warning/40 bg-warning/10 px-3.5 py-2.5 font-mono text-[12.5px] font-semibold text-warning">{{ purchaseWarning }}</div>

          <!-- 操作 -->
          <div ref="purchaseActionsRef" class="mt-[18px] flex flex-wrap gap-3">
            <Button v-if="requiresLogin" class="mx-action h-12 w-full text-[16px] font-bold" @click="goLogin">{{ t('productDetail.loginToBuy') }}</Button>
            <template v-else>
              <Button class="mx-action h-12 flex-1 text-[16px] font-bold" :disabled="!canPurchase" @click="buyNow"><Zap /> {{ t('productDetail.buyNow') }}</Button>
              <Button variant="outline" class="h-12 text-[16px] font-bold" :disabled="!canPurchase" @click="addToCart"><ShoppingCart /> {{ t('productDetail.addToCart') }}</Button>
            </template>
          </div>

          <div class="mt-4 flex items-center gap-3 rounded-md border border-info/40 bg-info/10 px-[18px] py-3.5 text-info">
            <component :is="product.fulfillment_type === 'manual' ? Pencil : TicketCheck" class="h-[22px] w-[22px] flex-none" />
            <span class="text-[13.5px] font-semibold">{{ product.fulfillment_type === 'manual' ? t('productDetail.deliveryReassuranceManual') : t('productDetail.deliveryReassurance') }}</span>
          </div>
        </div>
      </section>

      <!-- 描述 / 详情 -->
      <section v-if="getLocalizedText(product.description) || product.content" class="py-9">
        <div class="mb-[22px] mt-3 flex gap-[26px] border-b border-border">
          <span class="-mb-px border-b-2 border-primary py-3.5 text-base font-bold text-foreground">{{ t('productDetail.details') }}</span>
        </div>
        <div class="prose max-w-none dark:prose-invert prose-a:text-primary prose-img:rounded-sm">
          <p v-if="getLocalizedText(product.description)">{{ getLocalizedText(product.description) }}</p>
          <div v-if="product.content" v-html="processHtmlForDisplay(getLocalizedText(product.content))"></div>
        </div>
      </section>

      <!-- 相关文章 -->
      <section v-if="relatedPosts.length" class="py-9">
        <div class="mb-[22px]">
          <p class="mx-label">{{ t('blog.relatedProducts') }}</p>
          <h2 class="mt-2 text-2xl font-extrabold tracking-[-0.02em]">{{ t('productDetail.relatedPosts') }}</h2>
        </div>
        <div class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(228px,1fr))]">
          <RouterLink v-for="rp in relatedPosts" :key="rp.id" class="mx-panel mx-panel-hover block h-full rounded-md border border-border bg-card p-[22px]" :to="`/blog/${rp.slug}`">
            <span class="font-mono text-[11px] text-muted-foreground tabular-nums">{{ formatRelatedPostDate(rp.published_at) }}</span>
            <h3 class="mt-2 line-clamp-2 text-[17px] font-bold">{{ getLocalizedText(rp.title) }}</h3>
            <p v-if="rp.summary" class="mt-2 line-clamp-2 text-sm text-muted-foreground">{{ getLocalizedText(rp.summary) }}</p>
            <span class="mt-3.5 inline-flex items-center gap-1.5 font-mono text-[11px] uppercase tracking-[0.14em] text-primary">{{ t('blog.readMore') }} <ChevronRight class="h-3.5 w-3.5" /></span>
          </RouterLink>
        </div>
      </section>

      <div class="py-6 text-center">
        <Button as-child variant="ghost" size="sm"><RouterLink :to="backToListTo"><ArrowLeft /> {{ t('productDetail.backToProducts') }}</RouterLink></Button>
      </div>

      <!-- 移动端固定购买条 -->
      <VaultProductMobileBar
        :visible="showMobileBar && !!product && !loading"
        :requires-login="requiresLogin"
        :can-purchase="canPurchase"
        :show-member-price="mobileBarShowMemberPrice"
        :member-price-display="mobileBarMemberPriceDisplay"
        :show-sku-promotion-price="mobileBarShowSkuPromotionPrice"
        :sku-promotion-price-display="mobileBarSkuPromotionPriceDisplay"
        :show-sku-price="mobileBarShowSkuPrice"
        :sku-price-display="mobileBarSkuPriceDisplay"
        :show-product-promotion-price="mobileBarShowProductPromotionPrice"
        :product-promotion-price-display="mobileBarProductPromotionPriceDisplay"
        :product-price-display="mobileBarProductPriceDisplay"
        @add-to-cart="addToCart"
        @buy-now="buyNow"
        @go-login="goLogin"
      />
    </template>

    <!-- 错误 -->
    <div v-else class="my-10 flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p>{{ t('productDetail.notFound') }}</p>
      <div class="mt-2 flex flex-wrap justify-center gap-2.5">
        <Button size="sm" @click="loadProduct"><RotateCw /> {{ t('errorBoundary.retry') }}</Button>
        <Button as-child variant="outline" size="sm"><RouterLink :to="backToListTo">{{ t('productDetail.backToProducts') }}</RouterLink></Button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  AlertCircle, ArrowLeft, ChevronRight, Lock, Minus, Package, Pencil, Plus,
  RotateCw, ShoppingCart, Tag, TicketCheck, UserPlus, Zap,
} from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { processHtmlForDisplay } from '../../utils/content'
import { getImageSrcSet, getImageVariantUrl, getLargestImageVariantUrl } from '../../utils/image'
import { useImageSrcSet } from '../../composables/useImageSrcSet'
import { useProductDetail } from '../../composables/useProductDetail'
import VaultProductMobileBar from './components/VaultProductMobileBar.vue'

const { t } = useI18n()

// 移动端固定购买条：IntersectionObserver 监听桌面购买区是否出屏
const purchaseActionsRef = ref<HTMLElement | null>(null)
const showMobileBar = ref(false)
let observer: IntersectionObserver | null = null

const setupMobileBarObserver = () => {
  if (observer) observer.disconnect()
  if (!purchaseActionsRef.value) return
  observer = new IntersectionObserver(
    (entries) => {
      const entry = entries[0]
      if (entry) showMobileBar.value = !entry.isIntersecting
    },
    { threshold: 0.1 },
  )
  observer.observe(purchaseActionsRef.value)
}

const {
  getLocalizedText, siteCurrency, formatPrice,
  getFulfillmentTypeLabel, getPurchaseTypeLabel, getStockStatusLabel, getStockBadgeVariant,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  hasSkuPromotionPrice, getSkuPromotionSaveAmount,
  hasPromotionRules, getPromotionRules,
  formatPromotionRule, formatWholesaleTier, formatRelatedPostDate, normalizeSkuId,
  loading, product, relatedPosts, currentImage, selectedSkuId, quantity, purchaseWarning,
  activeSkus, selectedSku,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuWholesaleRules,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  showSelectedSkuMemberBadge,
  isSkuPurchasable, skuDisplayText, skuStockText,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, requiresSKUSelection, canPurchase, cannotPurchaseReason,
  categoryName, images,
  backToListTo,
  addToCart, buyNow, goLogin, loadProduct,
  mobileBarShowMemberPrice, mobileBarMemberPriceDisplay,
  mobileBarShowSkuPromotionPrice, mobileBarSkuPromotionPriceDisplay,
  mobileBarShowSkuPrice, mobileBarSkuPriceDisplay,
  mobileBarShowProductPromotionPrice, mobileBarProductPromotionPriceDisplay, mobileBarProductPriceDisplay,
} = useProductDetail({ onLoaded: () => setupMobileBarObserver() })

const stockBadgeVariant = computed<'neutral' | 'warning' | 'info' | 'success'>(() => {
  const variant = getStockBadgeVariant(product.value?.stock_status)
  if (variant === 'destructive') return 'neutral'
  if (variant === 'warning') return 'warning'
  if (variant === 'info') return 'info'
  return 'success'
})

onUnmounted(() => {
  if (observer) {
    observer.disconnect()
    observer = null
  }
})

// 详情大图用 1600 档（桌面 2x 下约 570 CSS px 仍清晰），档位缺失时回落原图。
const detailVariantFailed = ref(false)
const detailImageVariants = computed(() => product.value?.image_variants || null)
const detailImageSrc = computed(() => {
  if (detailVariantFailed.value) return currentImage.value
  return getLargestImageVariantUrl(currentImage.value, detailImageVariants.value)
    || getImageVariantUrl(currentImage.value, 1600)
    || currentImage.value
})
const onDetailImageError = () => {
  detailVariantFailed.value = true
}
watch(currentImage, () => {
  detailVariantFailed.value = false
})
// 主图按 DPR 选档位：没有 srcset 时浏览器只会拿 src 里的 1600 档。
const detailSrcSet = computed(() => {
  if (detailVariantFailed.value) return ''
  return getImageSrcSet(currentImage.value, detailImageVariants.value)
})
// 缩略图实际只有 74px，交给浏览器按 DPR 在档位目录里挑。
// 档位不可用时（服务端对不比原图小的档位回 404）去掉该缩略图的 srcset，回落原图。
const { srcSetFor, markFailed } = useImageSrcSet()
const thumbSrcSet = (image: string) => srcSetFor(image, detailImageVariants.value)
</script>
