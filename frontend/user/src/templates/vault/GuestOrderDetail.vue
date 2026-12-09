<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <div class="my-5 flex items-start justify-between gap-4">
      <div>
        <p class="mx-label">{{ t('guestOrderDetail.title') }}</p>
        <h1 class="mb-1.5 mt-2.5 text-[34px] font-extrabold tracking-[-0.02em]">{{ t('guestOrderDetail.title') }}</h1>
        <p class="text-muted-foreground">{{ t('guestOrderDetail.subtitle') }}</p>
        <hr class="mx-divider mt-4" />
      </div>
      <RouterLink class="mt-1 font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground transition-colors hover:text-primary" to="/guest/orders">{{ t('guestOrderDetail.backSearch') }}</RouterLink>
    </div>

    <!-- 游客验证 -->
    <div v-if="viewState === 'auth'" class="mx-panel mb-[18px] rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-1.5 flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('guestOrderDetail.authTitle') }}</h2>
      <p class="mb-3.5 text-[13px] text-muted-foreground">{{ t('guestOrderDetail.authHint') }}</p>
      <div class="grid gap-3 sm:grid-cols-2">
        <Input v-model="auth.email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
        <Input v-model="auth.order_password" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
      </div>
      <div v-if="authError" class="mt-3.5 rounded-sm border border-danger/40 bg-danger/10 px-3 py-2.5 font-mono text-[12px] font-semibold text-danger">{{ authError }}</div>
      <div class="mt-3.5 flex flex-wrap gap-3">
        <Button type="button" size="sm" @click="handleAuthSubmit">{{ t('guestOrderDetail.authSubmit') }}</Button>
        <Button type="button" variant="ghost" size="sm" @click="clearAuth">{{ t('guestOrderDetail.authClear') }}</Button>
      </div>
    </div>

    <!-- Loading -->
    <div v-if="viewState === 'loading'" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <div class="mb-4 h-5 w-[35%] rounded-sm bg-secondary"></div>
      <div class="h-[200px] rounded-sm bg-secondary"></div>
    </div>

    <!-- 不存在 -->
    <div v-else-if="viewState === 'empty'" class="my-6 flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p>{{ t('guestOrderDetail.notFound') }}</p>
    </div>

    <template v-else-if="viewState === 'detail' && order">
      <div class="mx-panel mb-[18px] flex flex-wrap items-start justify-between gap-[18px] rounded-md border border-border bg-card p-[22px]">
        <div>
          <div class="mx-label-dim">{{ t('orders.orderNo') }}</div>
          <div class="mx-stat-value mt-1 font-bold">{{ order.order_no }}</div>
          <div class="mt-1.5 font-mono text-[12px] text-muted-foreground">{{ t('orderDetail.createdAtLabel') }}：{{ formatDate(order.created_at) }}</div>
        </div>
        <div>
          <div class="mx-label-dim">{{ t('orderDetail.amountTotal') }}</div>
          <div class="mx-stat-value mt-1 text-2xl font-extrabold">{{ formatMoney(order.total_amount, order.currency) }}</div>
        </div>
        <div class="flex flex-wrap items-center gap-2.5">
          <Badge :variant="statusVariant(order.status)">{{ statusLabel(order.status) }}</Badge>
          <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="mx-action">
            <RouterLink :to="`/pay?guest=1&order_no=${order.order_no}`">{{ t('orders.payNow') }}</RouterLink>
          </Button>
          <Button
            v-if="order.status === 'pending_payment'"
            type="button"
            variant="outline"
            size="sm"
            class="border-danger text-danger hover:bg-danger/10"
            :disabled="canceling"
            @click="cancelOrder"
          >
            {{ t('orderDetail.cancel') }}
          </Button>
        </div>
      </div>

      <VaultOrderBody
        :order="order"
        variant="guest"
        :fulfillment-downloading="fulfillmentDownloading"
        @download="handleDownloadFulfillment"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { AlertCircle } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import VaultOrderBody from './components/VaultOrderBody.vue'
import { useGuestOrderDetail } from '../../composables/useGuestOrderDetail'

const { t } = useI18n()

const {
  order, authError, auth, viewState, handleAuthSubmit, clearAuth,
  fulfillmentDownloading, handleDownloadFulfillment, canceling, cancelOrder,
  statusLabel, statusVariant, formatDate, formatMoney,
} = useGuestOrderDetail()
</script>
