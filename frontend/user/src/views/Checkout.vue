<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <div class="mb-8">
        <div class="mx-label mb-2">{{ t('checkoutSteps.label') }}</div>
        <h1 class="text-3xl font-bold tracking-tight text-foreground">{{ t('checkout.title') }}</h1>
        <p class="mt-2 text-sm text-muted-foreground">{{ t('checkout.subtitle') }}</p>
        <hr class="mx-divider mt-6" />
      </div>

      <CheckoutSteps
        class="mb-8"
        current-step="checkout"
        :step-keys="isBuyNowMode ? ['checkout', 'payment'] : ['cart', 'checkout', 'payment']"
      />

      <EmptyState
        v-if="cartItems.length === 0"
        icon="cart"
        :title="t('checkout.empty')"
        :action-label="t('checkout.emptyAction')"
        action-to="/products"
      />

      <div v-else class="grid grid-cols-1 gap-8 lg:grid-cols-3">
        <div class="space-y-6 lg:col-span-2">
          <div class="mx-panel p-6">
            <h2 class="mb-4 text-lg font-bold tracking-tight text-foreground">{{ t('checkout.itemsTitle') }}</h2>
            <div class="space-y-4">
              <div
                v-for="item in cartItems"
                :key="cartItemKey(item)"
                class="rounded-sm border p-4"
                :class="itemStockExceeded(item)
                  ? 'border-warning/40 bg-warning/10'
                  : 'border-border bg-secondary/40'"
              >
                <div class="flex min-w-0 items-start gap-3">
                  <div class="h-16 w-16 shrink-0 overflow-hidden rounded-sm border border-border bg-muted transition-colors duration-200 hover:border-primary/50 sm:h-20 sm:w-20">
                    <SmartImage
                      :src="checkoutItemImage(item)"
                      :alt="getLocalizedText(item.title)"
                      img-class="h-full w-full object-cover"
                    />
                  </div>
                  <div class="min-w-0">
                    <router-link
                      :to="`/products/${item.slug}`"
                      class="line-clamp-2 font-semibold tracking-tight text-foreground hover:text-primary transition-colors"
                    >
                      {{ getLocalizedText(item.title) }}
                    </router-link>
                    <div class="mt-1.5 text-xs text-muted-foreground">
                      <span class="mx-label-dim">{{ t('checkout.quantityLabel') }}</span>
                      <span class="font-mono tabular-nums ml-1.5">{{ item.quantity }}</span>
                    </div>
                    <div v-if="itemSkuDisplay(item)" class="mt-1 text-xs text-muted-foreground">
                      <span class="mx-label-dim">{{ t('checkout.skuLabel') }}</span>
                      <span class="font-mono ml-1.5">{{ itemSkuDisplay(item) }}</span>
                    </div>
                    <div
                      v-if="itemStockHint(item)"
                      class="mt-1 text-xs"
                      :class="itemStockExceeded(item)
                        ? 'text-warning'
                        : 'text-muted-foreground'"
                    >
                      {{ itemStockHint(item) }}
                    </div>
                    <div class="mt-2 flex flex-wrap items-baseline gap-3">
                      <span
                        class="inline-flex items-baseline whitespace-nowrap font-mono tabular-nums"
                        :class="checkoutItemHasPriceDiscount(item) ? 'text-destructive' : 'text-foreground'"
                      >
                        <span class="text-xl font-bold leading-none">{{ checkoutItemPriceParts(item).integer }}</span>
                        <span class="text-xs font-semibold">{{ checkoutItemPriceParts(item).decimal }}</span>
                        <span class="ml-1 text-xs font-semibold">{{ checkoutItemCurrency }}</span>
                        <span v-if="checkoutItemHasPriceDiscount(item)" class="ml-1.5 text-xs font-normal">
                          {{ t('checkout.discountedPriceLabel') }}
                        </span>
                      </span>
                      <span
                        v-if="checkoutItemHasPriceDiscount(item)"
                        class="inline-flex items-baseline whitespace-nowrap font-mono tabular-nums text-xs text-muted-foreground line-through"
                      >
                        <span>{{ checkoutItemOriginalPriceParts(item).integer }}</span>
                        <span>{{ checkoutItemOriginalPriceParts(item).decimal }}</span>
                        <span class="ml-1">{{ checkoutItemCurrency }}</span>
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <CheckoutManualForm
            :manual-form-products="manualFormProducts"
            v-model="manualFormData"
            :submit-attempted="submitAttempted"
            :get-manual-field-label="getManualFieldLabel"
            :get-manual-field-placeholder="getManualFieldPlaceholder"
            :manual-field-error="manualFieldError"
          />

          <div class="mx-panel p-6">
            <h2 class="mb-4 text-lg font-bold tracking-tight text-foreground">{{ t('checkout.buyerNoteTitle') }}</h2>
            <Textarea
              v-model="buyerNote"
              :rows="3"
              class="resize-y"
              :placeholder="t('checkout.buyerNotePlaceholder')"
              :maxlength="buyerNoteMaxLength + 50"
            />
            <div class="mt-2 flex items-center justify-between gap-3 text-xs">
              <p class="text-muted-foreground">{{ t('checkout.buyerNoteHint') }}</p>
              <p :class="buyerNoteTooLong ? 'text-destructive font-semibold' : 'text-muted-foreground'" class="font-mono tabular-nums whitespace-nowrap">
                {{ buyerNoteLength }} / {{ buyerNoteMaxLength }}
              </p>
            </div>
            <p v-if="buyerNoteTooLong" class="mt-1 text-xs text-destructive">{{ t('checkout.buyerNoteTooLong', { max: buyerNoteMaxLength }) }}</p>
          </div>

          <div v-if="!isResellerTenant" class="mx-panel p-6">
            <h2 class="mb-4 text-lg font-bold tracking-tight text-foreground">{{ t('checkout.couponTitle') }}</h2>
            <Input
              v-model="couponCode"
              type="text"
              class="h-11"
              :placeholder="t('checkout.couponPlaceholder')"
            />
          </div>

          <div
            v-if="!userAuthStore.isAuthenticated"
            class="mx-panel p-6 space-y-4"
          >
            <h2 class="text-lg font-bold tracking-tight text-foreground">{{ t('checkout.modeTitle') }}</h2>
            <div class="flex flex-wrap gap-3">
              <Button
                :variant="checkoutMode === 'guest' ? 'default' : 'secondary'"
                class="mx-action"
                @click="checkoutMode = 'guest'"
              >
                {{ t('checkout.guestPurchase') }}
              </Button>
              <Button as-child variant="outline">
                <router-link to="/auth/login">
                  {{ t('checkout.memberPurchase') }}
                </router-link>
              </Button>
            </div>

            <div v-if="checkoutMode === 'guest'" class="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Input
                v-model="guestEmail"
                type="email"
                class="h-11"
                :placeholder="t('checkout.guestEmailPlaceholder')"
              />
              <Input
                v-model="guestPassword"
                type="password"
                class="h-11"
                :placeholder="t('checkout.guestPasswordPlaceholder')"
              />
            </div>

            <div v-if="checkoutMode === 'guest' && guestCaptchaEnabled" class="space-y-2">
              <p class="mx-label-dim">{{ t('auth.common.captchaLabel') }}</p>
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

            <div v-if="checkoutMode === 'guest'" class="mb-3 rounded-sm border border-success/40 bg-success/10 p-3 text-sm text-success">
              <p class="font-semibold">{{ t('checkout.guestInstructions.title') }}</p>
              <ul class="mt-2 space-y-1 list-disc pl-5">
                <li>{{ t('checkout.guestInstructions.email') }}</li>
                <li>{{ t('checkout.guestInstructions.password') }}</li>
              </ul>
            </div>
            <p v-if="checkoutMode === 'guest' && guestEmail && !guestEmailValid" class="text-xs text-destructive">
              {{ t('error.email_invalid') }}
            </p>
          </div>
        </div>

        <div class="h-fit mx-panel p-6 lg:sticky lg:top-24">
          <h2 class="mb-4 text-lg font-bold tracking-tight text-foreground">{{ t('checkout.submitTitle') }}</h2>
          <p class="mb-4 rounded-sm border border-border bg-secondary/50 p-3 text-xs text-muted-foreground">
            {{ t('checkout.submitHint') }}
          </p>

          <div class="mb-4 space-y-3 text-sm">
            <div class="flex items-center justify-between gap-4">
              <span class="mx-label-dim">{{ t('cart.itemsCount') }}</span>
              <span class="font-mono tabular-nums text-foreground">{{ totalItems }}</span>
            </div>
            <div class="flex items-center justify-between gap-4">
              <span class="mx-label-dim">{{ t('checkout.previewOriginal') }}</span>
              <span class="font-mono tabular-nums text-foreground">{{ formatPrice(previewOriginal, previewCurrency) }}</span>
            </div>
            <template v-if="!isResellerTenant">
              <div class="flex items-center justify-between gap-4">
                <span class="mx-label-dim">{{ t('checkout.previewCoupon') }}</span>
                <span
                  class="font-mono tabular-nums"
                  :class="hasPositiveAmount(previewCoupon) ? 'text-destructive' : 'text-foreground'"
                >
                  {{ formatDiscountPrice(previewCoupon, previewCurrency) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="mx-label-dim">{{ t('checkout.previewPromotion') }}</span>
                <span
                  class="font-mono tabular-nums"
                  :class="hasPositiveAmount(previewPromotion) ? 'text-destructive' : 'text-foreground'"
                >
                  {{ formatDiscountPrice(previewPromotion, previewCurrency) }}
                </span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="mx-label-dim">{{ t('checkout.previewWholesale') }}</span>
                <span
                  class="font-mono tabular-nums"
                  :class="hasPositiveAmount(previewWholesale) ? 'text-success' : 'text-foreground'"
                >
                  {{ formatDiscountPrice(previewWholesale, previewCurrency) }}
                </span>
              </div>
            </template>
            <div v-if="Number(previewMemberDiscount) > 0" class="flex items-center justify-between gap-4">
              <span class="mx-label-dim">{{ t('checkout.previewMemberDiscount') }}</span>
              <span class="font-mono tabular-nums text-warning">-{{ formatPrice(previewMemberDiscount, previewCurrency) }}</span>
            </div>
            <hr class="mx-divider" />
            <div class="flex items-center justify-between gap-4 text-foreground">
              <span class="mx-label">{{ t('checkout.previewTotal') }}</span>
              <span class="font-mono tabular-nums text-lg font-bold mx-glow">{{ formatPrice(previewTotal, previewCurrency) }}</span>
            </div>
          </div>

          <div v-if="previewLoading || couponRefreshing" class="mb-3 text-xs text-muted-foreground">
            {{ previewStatusText }}
          </div>
          <Alert
            v-if="checkoutAlert"
            :variant="pageAlertVariant(checkoutAlert.level)"
            :class="['mb-4', pageAlertToneClass(checkoutAlert.level)]"
          >
            <AlertDescription>{{ checkoutAlert.message }}</AlertDescription>
          </Alert>

          <!-- Payment Channel Selection -->
          <div class="mb-4 border-t border-border pt-4">
            <h3 class="mb-3 text-sm font-bold tracking-tight text-foreground">{{ t('checkout.paymentMethod') }}</h3>

            <!-- Wallet Balance -->
            <div v-if="showBalanceOption" class="mb-3 rounded-sm border border-border bg-secondary/40 p-3">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <div class="mx-label-dim">{{ t('payment.walletBalanceLabel') }}</div>
                  <div class="mt-0.5 font-mono tabular-nums text-sm font-semibold text-foreground">
                    {{ walletLoading ? t('common.loading') : formatPrice(walletBalance, previewCurrency) }}
                  </div>
                </div>
                <label class="inline-flex items-center gap-2 text-xs text-muted-foreground">
                  <input v-model="useBalance" type="checkbox" class="h-4 w-4 accent-primary" :disabled="walletOnlyPayment" />
                  <span>{{ t('payment.useBalance') }}</span>
                </label>
              </div>
              <div v-if="walletOnlyPayment" class="mt-2 text-xs text-warning">
                {{ t('payment.walletOnlyHint') }}
              </div>
              <div v-if="useBalance" class="mt-2 space-y-1 text-xs text-muted-foreground">
                <div>{{ t('payment.walletDeductLabel') }}：{{ expectedWalletPaidDisplay }}</div>
                <div v-if="!walletOnlyPayment">{{ t('payment.onlinePayLabel') }}：{{ expectedOnlinePayDisplay }}</div>
                <div v-if="walletOnlyPayment && expectedOnlinePayCents > 0" class="text-warning">
                  {{ t('payment.walletInsufficientHint') }}
                </div>
              </div>
            </div>

            <!-- Channel Grid (hidden in wallet-only mode) -->
            <template v-if="!walletOnlyPayment">
              <!-- 三态顺序：loading → load-failed → channels → empty（与 #48 同口径） -->
              <div v-if="requiresOnlineChannel && paymentChannelsView === 'loading'" class="grid grid-cols-2 gap-2" aria-busy="true">
                <div
                  v-for="idx in 2"
                  :key="`channel-skeleton-${idx}`"
                  class="animate-pulse rounded-sm border border-border bg-secondary/40 p-2.5"
                >
                  <div class="flex items-center gap-2">
                    <div class="h-5 w-5 shrink-0 rounded-sm bg-muted"></div>
                    <div class="h-3.5 w-20 rounded-sm bg-muted"></div>
                  </div>
                </div>
              </div>
              <div v-else-if="requiresOnlineChannel && paymentChannelsView === 'load-failed'" class="rounded-sm border border-warning/40 bg-warning/10 p-3 text-xs text-warning">
                <div>{{ t('checkout.paymentChannelsLoadFailed') }}</div>
                <button
                  type="button"
                  class="mt-2 rounded-sm border border-warning/50 px-2.5 py-1 font-medium text-warning transition-colors hover:bg-warning/10"
                  @click="retryPaymentChannels"
                >
                  {{ t('common.retry') }}
                </button>
              </div>
              <div v-else-if="requiresOnlineChannel && paymentChannels.length > 0" class="grid grid-cols-2 gap-2">
                <button v-for="channel in paymentChannels" :key="channel.id"
                  type="button"
                  :disabled="isChannelDisabledForAmount(channel)"
                  :title="isChannelDisabledForAmount(channel) ? channelAmountLimitHint(channel) : ''"
                  @click="handleSelectChannel(channel)"
                  class="mx-press text-left rounded-sm border p-2.5 transition-colors disabled:cursor-not-allowed disabled:opacity-60"
                  :class="selectedChannelId === channel.id && !isChannelDisabledForAmount(channel) ? 'border-primary/50 bg-primary/10' : 'bg-card border-border hover:border-primary/40 hover:bg-secondary'">
                  <div class="flex items-center gap-2">
                    <img v-if="channel.icon" :src="getImageUrl(channel.icon)" loading="lazy" class="h-5 w-5 object-contain shrink-0" />
                    <div class="text-sm text-foreground font-medium truncate">{{ channel.name }}</div>
                  </div>
                  <div v-if="channel.fee_policy === 'customer_surcharge'" class="mt-1 space-y-0.5 font-mono text-[11px] uppercase tracking-[0.12em] text-warning">
                    <div>{{ t('payment.feeLabel') }}：{{ formatChannelFeeRate(channel) }}</div>
                    <div>{{ t('payment.fixedFeeLabel') }}：{{ formatChannelFixedFee(channel) }}</div>
                  </div>
                  <div v-if="isChannelDisabledForAmount(channel)" class="mt-1 text-xs text-warning">
                    {{ channelAmountLimitHint(channel) }}
                  </div>
                </button>
              </div>
              <div v-else-if="requiresOnlineChannel" class="text-xs text-muted-foreground">
                {{ t('checkout.noPaymentChannels') }}
              </div>
              <div v-if="requiresOnlineChannel && channelSelectionCleared" class="mt-2 text-xs text-warning">
                {{ t('checkout.channelSelectionCleared') }}
              </div>
            </template>
            <div v-if="!requiresOnlineChannel" class="text-xs text-success">
              {{ t('checkout.walletCoversAll') }}
            </div>
          </div>

          <Button
            size="lg"
            class="w-full mx-action"
            :disabled="!canSubmit"
            @click="handleSubmit"
          >
            {{ submitting ? t('checkout.submitting') : t('checkout.submitButton') }}
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { pageAlertVariant, pageAlertToneClass } from '../utils/alerts'
import ImageCaptcha from '../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../components/captcha/TurnstileCaptcha.vue'
import CheckoutManualForm from '../components/checkout/CheckoutManualForm.vue'
import EmptyState from '../components/EmptyState.vue'
import SmartImage from '../components/SmartImage.vue'
import CheckoutSteps from '../components/checkout/CheckoutSteps.vue'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Button } from '@/components/ui/button'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { useCheckout } from '../composables/useCheckout'

const { t } = useI18n()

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

// 这两个引用仅通过模板字符串 ref 绑定（刷新/重置逻辑在 composable 内），
// vue-tsc 不将字符串模板 ref 计为使用，这里显式标记避免 noUnusedLocals 误报。
void guestImageCaptchaRef
void guestTurnstileRef
</script>
