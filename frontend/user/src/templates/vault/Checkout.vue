<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <nav class="flex flex-wrap items-center gap-1.5 py-5 pb-2 font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
      <RouterLink to="/" class="transition-colors hover:text-primary">{{ t('nav.home') }}</RouterLink>
      <ChevronRight class="h-3.5 w-3.5 flex-none" />
      <RouterLink v-if="!isBuyNowMode" to="/cart" class="transition-colors hover:text-primary">{{ t('cart.title') }}</RouterLink>
      <ChevronRight v-if="!isBuyNowMode" class="h-3.5 w-3.5 flex-none" />
      <span class="text-foreground">{{ t('checkout.title') }}</span>
    </nav>

    <header class="mb-5 mt-2">
      <p class="mx-label">{{ t('checkout.title') }}</p>
      <h1 class="mb-1.5 mt-2.5 text-[32px] font-extrabold tracking-[-0.025em]">{{ t('checkout.title') }}</h1>
      <p class="text-muted-foreground">{{ t('checkout.subtitle') }}</p>
      <hr class="mx-divider mt-4" />
    </header>

    <VaultCheckoutSteps current="checkout" :skip-cart="isBuyNowMode" />

    <!-- 空 -->
    <div v-if="cartItems.length === 0" class="my-8 flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <ShoppingCart class="h-10 w-10 opacity-60" />
      <p>{{ t('checkout.empty') }}</p>
      <Button as-child class="mt-2" size="sm"><RouterLink to="/products">{{ t('checkout.emptyAction') }}</RouterLink></Button>
    </div>

    <div v-else class="grid items-start gap-7 lg:grid-cols-[minmax(0,1fr)_360px]">
      <div class="grid min-w-0 gap-[18px]">
        <!-- 商品确认 -->
        <section class="mx-panel rounded-md border border-border bg-card p-5">
          <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('checkout.itemsTitle') }}</h2>
          <div class="grid gap-3">
            <div
              v-for="item in cartItems"
              :key="cartItemKey(item)"
              class="flex gap-3.5 rounded-md border border-border bg-secondary p-3.5"
              :class="{ 'border-warning/60 bg-warning/10': itemStockExceeded(item) }"
            >
              <div class="relative grid h-16 w-16 flex-none place-items-center overflow-hidden rounded-sm border border-border bg-secondary">
                <img v-if="checkoutItemImage(item)" :src="checkoutItemImage(item)" :srcset="checkoutSrcSet(item) || undefined" sizes="64px" :alt="getLocalizedText(item.title)" loading="lazy" class="absolute inset-0 h-full w-full object-cover" @error="markFailed(checkoutItemImage(item))" />
                <Package v-else class="h-7 w-7 text-muted-foreground" />
              </div>
              <div class="min-w-0 flex-1">
                <RouterLink :to="`/products/${item.slug}`" class="block font-bold hover:text-primary">{{ getLocalizedText(item.title) }}</RouterLink>
                <div class="mt-0.5 font-mono text-[12.5px] text-muted-foreground tabular-nums">{{ t('checkout.quantityLabel') }}：{{ item.quantity }}</div>
                <div v-if="itemSkuDisplay(item)" class="mt-0.5 font-mono text-[12.5px] text-muted-foreground">{{ t('checkout.skuLabel') }}：{{ itemSkuDisplay(item) }}</div>
                <div v-if="itemStockHint(item)" class="mt-0.5 font-mono text-[12.5px]" :class="itemStockExceeded(item) ? 'text-warning' : 'text-muted-foreground'">{{ itemStockHint(item) }}</div>
              </div>
              <div class="flex-none text-right">
                <span class="mx-stat-value inline-flex items-baseline font-bold" :class="checkoutItemHasPriceDiscount(item) ? 'text-primary' : 'text-foreground'">
                  <b class="text-[19px]">{{ checkoutItemPriceParts(item).integer }}</b><small class="text-xs font-bold">{{ checkoutItemPriceParts(item).decimal }}</small><em class="ml-0.5 text-[11px] font-bold not-italic">{{ checkoutItemCurrency }}</em>
                </span>
                <span v-if="checkoutItemHasPriceDiscount(item)" class="mt-0.5 block font-mono text-[11px] text-muted-foreground line-through">
                  {{ checkoutItemOriginalPriceParts(item).integer }}{{ checkoutItemOriginalPriceParts(item).decimal }} {{ checkoutItemCurrency }}
                </span>
              </div>
            </div>
          </div>
        </section>

        <!-- 自定义表单（复用） -->
        <CheckoutManualForm
          v-if="manualFormProducts.length"
          :manual-form-products="manualFormProducts"
          v-model="manualFormData"
          :submit-attempted="submitAttempted"
          :get-manual-field-label="getManualFieldLabel"
          :get-manual-field-placeholder="getManualFieldPlaceholder"
          :manual-field-error="manualFieldError"
        />

        <!-- 买家留言 -->
        <section class="mx-panel rounded-md border border-border bg-card p-5">
          <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('checkout.buyerNoteTitle') }}</h2>
          <Textarea
            v-model="buyerNote"
            :rows="3"
            class="resize-y"
            :placeholder="t('checkout.buyerNotePlaceholder')"
            :maxlength="buyerNoteMaxLength + 50"
          />
          <div class="mt-2 flex items-center justify-between gap-3 text-xs">
            <p class="text-muted-foreground">{{ t('checkout.buyerNoteHint') }}</p>
            <p :class="buyerNoteTooLong ? 'text-primary font-bold' : 'text-muted-foreground'" class="font-mono tabular-nums whitespace-nowrap">
              {{ buyerNoteLength }} / {{ buyerNoteMaxLength }}
            </p>
          </div>
          <p v-if="buyerNoteTooLong" class="mt-1 text-xs text-destructive">{{ t('checkout.buyerNoteTooLong', { max: buyerNoteMaxLength }) }}</p>
        </section>

        <!-- 优惠码 -->
        <section v-if="!isResellerTenant" class="mx-panel rounded-md border border-border bg-card p-5">
          <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('checkout.couponTitle') }}</h2>
          <Input v-model="couponCode" type="text" class="h-11" :placeholder="t('checkout.couponPlaceholder')" />
        </section>

        <!-- 下单方式 -->
        <section v-if="!userAuthStore.isAuthenticated" class="mx-panel rounded-md border border-border bg-card p-5">
          <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('checkout.modeTitle') }}</h2>
          <div class="mb-3.5 flex flex-wrap gap-2.5">
            <Button type="button" size="sm" :variant="checkoutMode === 'guest' ? 'default' : 'outline'" @click="checkoutMode = 'guest'">{{ t('checkout.guestPurchase') }}</Button>
            <Button as-child variant="outline" size="sm"><RouterLink to="/auth/login">{{ t('checkout.memberPurchase') }}</RouterLink></Button>
          </div>

          <template v-if="checkoutMode === 'guest'">
            <div class="grid gap-3 sm:grid-cols-2">
              <Input v-model="guestEmail" type="email" class="h-11" :placeholder="t('checkout.guestEmailPlaceholder')" />
              <Input v-model="guestPassword" type="password" class="h-11" :placeholder="t('checkout.guestPasswordPlaceholder')" />
            </div>

            <div v-if="guestCaptchaEnabled" class="mt-3.5">
              <p class="mx-label-dim mb-2">{{ t('auth.common.captchaLabel') }}</p>
              <ImageCaptcha
                v-if="captchaProvider === 'image'"
                ref="guestImageCaptchaRef"
                v-model="guestCaptchaPayload"
                :disabled="submitting"
                @config-stale="handleGuestCaptchaConfigStale"
              />
              <TurnstileCaptcha
                v-else-if="captchaProvider === 'turnstile'"
                ref="guestTurnstileRef"
                v-model="guestTurnstileToken"
                :site-key="guestTurnstileSiteKey"
              />
            </div>

            <div class="mt-3.5 rounded-sm border border-info/40 bg-info/10 px-3.5 py-3 text-[13px] text-info">
              <p class="font-mono text-[12px] uppercase tracking-[0.12em] font-bold">{{ t('checkout.guestInstructions.title') }}</p>
              <ul class="mt-2 grid list-disc gap-0.5 pl-4.5">
                <li>{{ t('checkout.guestInstructions.email') }}</li>
                <li>{{ t('checkout.guestInstructions.password') }}</li>
              </ul>
            </div>
            <p v-if="guestEmail && !guestEmailValid" class="mt-2 font-mono text-[12px] text-danger">{{ t('error.email_invalid') }}</p>
          </template>
        </section>
      </div>

      <!-- 右栏：汇总 + 支付 -->
      <aside class="mx-panel sticky top-[90px] rounded-md border border-border bg-card p-[22px]">
        <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('checkout.submitTitle') }}</h2>
        <p class="mb-4 rounded-sm border border-border bg-secondary px-3 py-2.5 font-mono text-[11.5px] leading-relaxed text-muted-foreground">{{ t('checkout.submitHint') }}</p>

        <div class="grid gap-2.5">
          <div class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('cart.itemsCount') }}</span><span class="font-semibold text-foreground tabular-nums">{{ totalItems }}</span></div>
          <div class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('checkout.previewOriginal') }}</span><span class="font-semibold text-foreground tabular-nums">{{ formatPrice(previewOriginal, previewCurrency) }}</span></div>
          <template v-if="!isResellerTenant">
            <div class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('checkout.previewCoupon') }}</span><span class="font-semibold tabular-nums" :class="hasPositiveAmount(previewCoupon) ? 'text-primary' : 'text-foreground'">{{ formatDiscountPrice(previewCoupon, previewCurrency) }}</span></div>
            <div class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('checkout.previewPromotion') }}</span><span class="font-semibold tabular-nums" :class="hasPositiveAmount(previewPromotion) ? 'text-primary' : 'text-foreground'">{{ formatDiscountPrice(previewPromotion, previewCurrency) }}</span></div>
            <div class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('checkout.previewWholesale') }}</span><span class="font-semibold tabular-nums" :class="hasPositiveAmount(previewWholesale) ? 'text-info' : 'text-foreground'">{{ formatDiscountPrice(previewWholesale, previewCurrency) }}</span></div>
          </template>
          <div v-if="Number(previewMemberDiscount) > 0" class="flex items-center justify-between font-mono text-[12.5px]"><span class="text-muted-foreground">{{ t('checkout.previewMemberDiscount') }}</span><span class="font-semibold text-warning tabular-nums">-{{ formatPrice(previewMemberDiscount, previewCurrency) }}</span></div>
          <div class="mt-1 flex items-center justify-between border-t border-border pt-3 font-bold text-foreground"><span>{{ t('checkout.previewTotal') }}</span><span class="mx-stat-value text-[22px] text-primary">{{ formatPrice(previewTotal, previewCurrency) }}</span></div>
        </div>

        <div v-if="previewLoading || couponRefreshing" class="mt-3 font-mono text-[11.5px] text-muted-foreground">{{ previewStatusText }}</div>
        <div v-if="checkoutAlert" class="mt-3.5 rounded-sm border px-3 py-2.5 font-mono text-[12px] font-semibold" :class="checkoutAlert.level === 'error' ? 'border-danger/40 bg-danger/10 text-danger' : 'border-warning/40 bg-warning/10 text-warning'">{{ checkoutAlert.message }}</div>

        <!-- 支付方式 -->
        <div class="my-[18px] border-t border-border pt-4">
          <h3 class="mx-label-dim mb-3">{{ t('checkout.paymentMethod') }}</h3>

          <div v-if="showBalanceOption" class="mb-3 rounded-sm border border-border bg-secondary p-3.5">
            <div class="flex items-start justify-between gap-2.5">
              <div>
                <div class="mx-label-dim">{{ t('payment.walletBalanceLabel') }}</div>
                <div class="mx-stat-value mt-0.5 text-[15px] font-bold text-foreground">{{ walletLoading ? t('common.loading') : formatPrice(walletBalance, previewCurrency) }}</div>
              </div>
              <label class="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                <input v-model="useBalance" type="checkbox" class="h-4 w-4 accent-[var(--ui-accent)]" :disabled="walletOnlyPayment" />
                <span>{{ t('payment.useBalance') }}</span>
              </label>
            </div>
            <div v-if="walletOnlyPayment" class="mt-2 font-mono text-[11.5px] text-warning">{{ t('payment.walletOnlyHint') }}</div>
            <div v-if="useBalance" class="mt-2.5 grid gap-0.5 font-mono text-[11.5px] text-muted-foreground">
              <div>{{ t('payment.walletDeductLabel') }}：{{ expectedWalletPaidDisplay }}</div>
              <div v-if="!walletOnlyPayment">{{ t('payment.onlinePayLabel') }}：{{ expectedOnlinePayDisplay }}</div>
              <div v-if="walletOnlyPayment && expectedOnlinePayCents > 0" class="text-warning">{{ t('payment.walletInsufficientHint') }}</div>
            </div>
          </div>

          <template v-if="!walletOnlyPayment">
            <!-- 三态顺序：loading → load-failed → channels → empty（与 #48 同口径） -->
            <div v-if="requiresOnlineChannel && paymentChannelsView === 'loading'" class="grid gap-2.5 sm:grid-cols-2" aria-busy="true">
              <div v-for="idx in 2" :key="`channel-skeleton-${idx}`" class="animate-pulse rounded-sm border border-border bg-secondary p-3">
                <div class="flex items-center gap-2">
                  <div class="h-5 w-5 flex-none rounded-[4px] bg-muted"></div>
                  <div class="h-3.5 w-20 rounded-sm bg-muted"></div>
                </div>
              </div>
            </div>
            <div v-else-if="requiresOnlineChannel && paymentChannelsView === 'load-failed'" class="rounded-sm border border-warning/40 bg-warning/10 p-3 font-mono text-[12px] text-warning">
              <div>{{ t('checkout.paymentChannelsLoadFailed') }}</div>
              <Button variant="outline" size="sm" class="mt-2 h-7 px-2.5 text-[12px]" @click="retryPaymentChannels">
                {{ t('common.retry') }}
              </Button>
            </div>
            <div v-else-if="requiresOnlineChannel && paymentChannels.length > 0" class="grid gap-2.5 sm:grid-cols-2">
              <button
                v-for="channel in paymentChannels"
                :key="channel.id"
                type="button"
                class="mx-press rounded-sm border bg-card p-2.5 text-left transition-colors"
                :class="[
                  selectedChannelId === channel.id && !isChannelDisabledForAmount(channel) ? 'border-primary bg-primary/10' : 'border-border hover:border-primary/50',
                  isChannelDisabledForAmount(channel) ? 'cursor-not-allowed opacity-55' : '',
                ]"
                :disabled="isChannelDisabledForAmount(channel)"
                :title="isChannelDisabledForAmount(channel) ? channelAmountLimitHint(channel) : ''"
                @click="handleSelectChannel(channel)"
              >
                <div class="flex items-center gap-2">
                  <img v-if="channel.icon" :src="getImageUrl(channel.icon)" loading="lazy" class="h-5 w-5 flex-none rounded-[4px] object-contain" />
                  <span class="truncate font-mono text-[13px] font-semibold text-foreground">{{ channel.name }}</span>
                </div>
                <div v-if="channel.fee_policy === 'customer_surcharge'" class="mt-1.5 grid gap-0.5 font-mono text-[11.5px] text-warning">
                  <div>{{ t('payment.feeLabel') }}：{{ formatChannelFeeRate(channel) }}</div>
                  <div>{{ t('payment.fixedFeeLabel') }}：{{ formatChannelFixedFee(channel) }}</div>
                </div>
                <div v-if="isChannelDisabledForAmount(channel)" class="mt-1 font-mono text-[11px] text-warning">{{ channelAmountLimitHint(channel) }}</div>
              </button>
            </div>
            <div v-else-if="requiresOnlineChannel" class="font-mono text-[12px] text-muted-foreground">{{ t('checkout.noPaymentChannels') }}</div>
            <div v-if="requiresOnlineChannel && channelSelectionCleared" class="mt-2 font-mono text-[11.5px] text-warning">{{ t('checkout.channelSelectionCleared') }}</div>
          </template>
          <div v-if="!requiresOnlineChannel" class="font-mono text-[12px] text-info">{{ t('checkout.walletCoversAll') }}</div>
        </div>

        <Button class="mx-action h-11 w-full font-bold" :disabled="!canSubmit" @click="handleSubmit">
          {{ submitting ? t('checkout.submitting') : t('checkout.submitButton') }}
        </Button>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronRight, Package, ShoppingCart } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import ImageCaptcha from '../../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../../components/captcha/TurnstileCaptcha.vue'
import CheckoutManualForm from '../../components/checkout/CheckoutManualForm.vue'
import VaultCheckoutSteps from './components/VaultCheckoutSteps.vue'
import { useCheckout } from '../../composables/useCheckout'
import { useImageSrcSet } from '../../composables/useImageSrcSet'

const { t } = useI18n()
// 条目缩略图按 DPR 选档位；档位不可用时去掉 srcset，回落原图。
const { srcSetFor, markFailed } = useImageSrcSet()
const checkoutSrcSet = (item: any) => srcSetFor(checkoutItemImage(item))

const {
  userAuthStore, getLocalizedText, formatPrice, getImageUrl,
  isBuyNowMode, cartItems, totalItems, cartItemKey, checkoutItemImage, itemSkuDisplay,
  itemStockExceeded, itemStockHint,
  checkoutItemCurrency, checkoutItemPriceParts, checkoutItemOriginalPriceParts, checkoutItemHasPriceDiscount,
  manualFormProducts, manualFormData, submitAttempted, getManualFieldLabel, getManualFieldPlaceholder, manualFieldError,
  buyerNote, buyerNoteMaxLength, buyerNoteLength, buyerNoteTooLong,
  couponCode, isResellerTenant,
  checkoutMode, guestEmail, guestPassword, guestEmailValid,
  guestCaptchaEnabled, captchaProvider, guestCaptchaPayload, guestTurnstileToken, guestTurnstileSiteKey,
  guestImageCaptchaRef, guestTurnstileRef, handleGuestCaptchaConfigStale,
  previewCurrency, previewOriginal, previewCoupon, previewPromotion, previewWholesale, previewMemberDiscount, previewTotal,
  previewLoading, couponRefreshing, previewStatusText, hasPositiveAmount, formatDiscountPrice, checkoutAlert,
  showBalanceOption, walletLoading, walletBalance, useBalance, walletOnlyPayment,
  expectedWalletPaidDisplay, expectedOnlinePayDisplay, expectedOnlinePayCents,
  requiresOnlineChannel, paymentChannels, paymentChannelsView, retryPaymentChannels, channelSelectionCleared,
  selectedChannelId, isChannelDisabledForAmount, channelAmountLimitHint,
  handleSelectChannel, formatChannelFeeRate, formatChannelFixedFee,
  submitting, canSubmit, handleSubmit,
} = useCheckout()

// 字符串模板 ref，逻辑在 composable 内，显式标记避免 noUnusedLocals 误报。
void guestImageCaptchaRef
void guestTurnstileRef
</script>
