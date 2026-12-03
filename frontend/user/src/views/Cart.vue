<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <div class="mb-8">
        <div class="mx-label mb-2">{{ t('checkoutSteps.label') }}</div>
        <h1 class="text-3xl font-bold tracking-tight text-foreground">{{ t('cart.title') }}</h1>
        <p class="mt-2 text-sm text-muted-foreground">{{ t('cart.subtitle') }}</p>
        <hr class="mx-divider mt-6" />
      </div>

      <CheckoutSteps class="mb-8" current-step="cart" />

      <!-- Empty State -->
      <EmptyState
        v-if="cartItems.length === 0"
        icon="cart"
        :title="t('cart.empty')"
        :action-label="t('cart.emptyAction')"
        action-to="/products"
      />

      <div v-else class="grid grid-cols-1 gap-8 lg:grid-cols-3">
        <div class="space-y-4 lg:col-span-2">
          <article
            v-for="item in cartItems"
            :key="cartItemKey(item)"
            class="mx-panel mx-panel-hover p-4 md:p-5"
          >
            <div class="flex gap-4 md:gap-5">
              <div
                class="h-20 w-20 flex-shrink-0 overflow-hidden rounded-sm border border-border bg-muted transition-colors duration-200 hover:border-primary/50"
              >
                <SmartImage
                  :src="cartItemImage(item)"
                  :alt="getLocalizedText(item.title)"
                  img-class="h-full w-full object-cover"
                />
              </div>

              <div class="flex-1 min-w-0">
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0">
                    <router-link
                      :to="`/products/${item.slug}`"
                      class="text-base md:text-lg font-bold tracking-tight text-foreground hover:text-primary transition-colors line-clamp-1"
                    >
                      {{ getLocalizedText(item.title) }}
                    </router-link>
                    <p class="mt-1 text-sm text-muted-foreground">
                      <span class="mx-label-dim">{{ t('cart.priceLabel') }}</span>
                      <span class="font-mono tabular-nums text-foreground ml-1.5">{{ formatPrice(item.priceAmount, totalCurrency) }}</span>
                    </p>
                    <p v-if="itemSkuDisplay(item)" class="mt-1 text-xs text-muted-foreground truncate">
                      <span class="mx-label-dim">{{ t('cart.skuLabel') }}</span>
                      <span class="font-mono ml-1.5">{{ itemSkuDisplay(item) }}</span>
                    </p>
                    <p v-if="itemStockHint(item)" class="mt-1 text-xs text-muted-foreground">{{ itemStockHint(item) }}</p>
                    <div class="mt-2 md:mt-3 flex flex-wrap gap-2">
                      <Badge
                        :variant="item.purchaseType === 'guest' ? 'warning' : 'success'"
                        size="xs"
                      >
                        {{ item.purchaseType === 'guest' ? t('productPurchase.guest') : t('productPurchase.member') }}
                      </Badge>
                      <Badge
                        :variant="item.fulfillmentType === 'auto' ? 'info' : 'neutral'"
                        size="xs"
                      >
                        {{ item.fulfillmentType === 'auto' ? t('products.fulfillmentType.auto') : t('products.fulfillmentType.manual') }}
                      </Badge>
                    </div>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    @click="removeWithUndo(item)"
                    class="shrink-0 min-h-[44px] gap-1.5 rounded-sm border-border text-muted-foreground hover:border-destructive hover:bg-destructive/10 hover:text-destructive"
                  >
                    <Trash2 class="h-4 w-4" />
                    <span>{{ t('cart.remove') }}</span>
                  </Button>
                </div>

                <div class="mt-3 md:mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3 md:pt-4">
                  <div class="flex items-center gap-2">
                    <Button
                      variant="secondary"
                      size="icon"
                      @click="updateQty(item, item.quantity - 1)"
                      :disabled="item.quantity <= itemPurchaseMin(item)"
                      class="h-10 w-10 rounded-sm text-base font-medium"
                    >
                      -
                    </Button>
                    <input
                      type="number"
                      :id="`cart-qty-${item.productId}`"
                      :name="`cart-qty-${item.productId}`"
                      :value="item.quantity"
                      @change="handleQtyChange(item, $event)"
                      :min="itemPurchaseMin(item)"
                      :max="itemMaxQuantity(item)"
                      class="cart-qty-input w-12 text-center text-sm font-mono tabular-nums text-foreground bg-transparent border-none p-0 focus:ring-0 focus:outline-none"
                    />
                    <Button
                      variant="secondary"
                      size="icon"
                      @click="updateQty(item, item.quantity + 1)"
                      :disabled="item.quantity >= itemMaxQuantity(item)"
                      class="h-10 w-10 rounded-sm text-base font-medium"
                    >
                      +
                    </Button>
                  </div>

                  <div class="text-right">
                    <p class="mx-label-dim">{{ t('checkout.totalPriceLabel') }}</p>
                    <p class="mt-0.5 font-mono tabular-nums text-sm font-semibold text-foreground">{{ itemSubtotal(item) }}</p>
                  </div>
                </div>
                <p v-if="quantityWarning(item)" class="mt-3 rounded-sm border border-warning/40 bg-warning/10 px-3 py-2 text-xs font-medium text-warning">
                  {{ quantityWarning(item) }}
                </p>
              </div>
            </div>
          </article>
        </div>

        <div class="h-fit mx-panel mx-corner p-6 lg:sticky lg:top-24">
          <h2 class="mb-4 text-lg font-bold tracking-tight text-foreground">{{ t('cart.summaryTitle') }}</h2>
          <div class="space-y-3 text-sm">
            <div class="flex items-center justify-between gap-4">
              <span class="mx-label-dim">{{ t('cart.itemsCount') }}</span>
              <span class="font-mono tabular-nums text-foreground">{{ totalItems }}</span>
            </div>
            <hr class="mx-divider" />
            <div class="flex items-center justify-between gap-4">
              <span class="mx-label-dim">{{ t('cart.totalLabel') }}</span>
              <span class="font-mono tabular-nums text-lg font-bold text-foreground mx-glow">{{ formatPrice(totalAmount, totalCurrency) }}</span>
            </div>
            <p class="rounded-sm border border-border bg-secondary/50 p-3 text-xs text-muted-foreground">
              {{ t('cart.disclaimer') }}
            </p>
          </div>

          <div class="mt-6 space-y-2">
            <Button as-child size="lg" class="w-full mx-action">
              <router-link to="/checkout">
                {{ t('cart.checkout') }}
              </router-link>
            </Button>
            <Button as-child variant="outline" size="lg" class="w-full">
              <router-link to="/products">
                {{ t('cart.emptyAction') }}
              </router-link>
            </Button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Trash2 } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import EmptyState from '../components/EmptyState.vue'
import SmartImage from '../components/SmartImage.vue'
import CheckoutSteps from '../components/checkout/CheckoutSteps.vue'
import { useCart } from '../composables/useCart'

const { t } = useI18n()

const {
  getLocalizedText, formatPrice, totalCurrency,
  cartItems, totalItems, totalAmount,
  cartItemKey, cartItemImage, itemSkuDisplay, itemSubtotal, itemStockHint, quantityWarning,
  itemPurchaseMin, itemMaxQuantity,
  removeWithUndo, updateQty, handleQtyChange,
} = useCart()
</script>
<style scoped>
.cart-qty-input {
  appearance: textfield;
}
.cart-qty-input::-webkit-outer-spin-button,
.cart-qty-input::-webkit-inner-spin-button {
  appearance: none;
  margin: 0;
}
.line-clamp-1 {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 1;
  line-clamp: 1;
}
</style>
