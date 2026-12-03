<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <header class="my-6">
      <p class="mx-label flex items-center gap-2"><ClipboardList class="h-3.5 w-3.5" /> {{ t('guestOrders.title') }}</p>
      <h1 class="mb-1.5 mt-3 text-[32px] font-extrabold tracking-[-0.025em]">{{ t('guestOrders.title') }}</h1>
      <p class="text-muted-foreground">{{ t('guestOrders.subtitle') }}</p>
      <hr class="mx-divider mt-4" />
    </header>

    <!-- 查询表单 -->
    <div class="mx-panel mb-5 rounded-md border border-border bg-card p-[22px]">
      <div v-if="hasSavedAuth" class="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-sm border border-border bg-secondary px-3.5 py-2.5 font-mono text-[12px] text-muted-foreground">
        <span>{{ t('guestOrders.savedHint', { email: savedAuth.email || '-' }) }}</span>
        <button type="button" class="font-mono text-[11.5px] uppercase tracking-[0.1em] text-muted-foreground transition-colors hover:text-primary" @click="clearSaved">{{ t('guestOrders.clearSaved') }}</button>
      </div>
      <div class="grid gap-3 grid-cols-1 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_auto]">
        <Input v-model="email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
        <Input v-model="orderPassword" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
        <Input v-model="orderNo" type="text" class="h-11" :placeholder="t('guestOrders.orderNoPlaceholder')" />
        <Button type="button" class="mx-action h-11" :disabled="loading" @click="handleSearch">
          <Search /> {{ loading ? t('guestOrders.searching') : t('guestOrders.search') }}
        </Button>
      </div>
      <p class="mt-3 text-[13px] text-muted-foreground">{{ t('guestOrders.tip') }}</p>
      <div v-if="error" class="mt-3.5 rounded-sm border border-danger/40 bg-danger/10 px-3 py-2.5 font-mono text-[12px] font-semibold text-danger">{{ error }}</div>
    </div>

    <!-- 空态 -->
    <div v-if="orders.length === 0 && !loading" class="flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <ClipboardList class="h-10 w-10 opacity-60" />
      <p>{{ emptyMessage }}</p>
    </div>

    <!-- 列表 -->
    <div v-else class="grid gap-3.5">
      <div v-for="order in orders" :key="order.order_no" class="mx-panel mx-panel-hover flex flex-wrap items-center justify-between gap-4 rounded-md border border-border bg-card px-5 py-[18px]">
        <div class="grid min-w-0 gap-1.5">
          <div class="mx-label-dim">{{ t('orders.orderNo') }}：<span class="ml-1 font-mono normal-case tracking-normal text-foreground">{{ order.order_no }}</span></div>
          <div class="mx-stat-value text-xl font-extrabold">{{ formatMoney(order.total_amount, order.currency) }}</div>
          <div v-if="hasDiscount(order)" class="flex flex-wrap gap-2.5 font-mono text-[11.5px]">
            <span v-if="hasDiscountAmount(order.discount_amount)" class="text-danger">{{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(order.discount_amount, order.currency) }}</span>
            <span v-if="hasDiscountAmount(order.promotion_discount_amount)" class="text-danger">{{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(order.promotion_discount_amount, order.currency) }}</span>
          </div>
          <div class="font-mono text-[12px] text-muted-foreground tabular-nums">{{ formatDate(order.created_at) }}</div>
        </div>
        <div class="flex flex-wrap items-center gap-2.5">
          <Badge :variant="statusVariant(order.status)">{{ statusLabel(order.status) }}</Badge>
          <RouterLink
            :to="{ name: 'guest-order-detail', params: { order_no: order.order_no } }"
            :class="buttonVariants({ variant: 'outline', size: 'sm' })"
          >
            <Eye /> {{ t('guestOrders.viewDetails') }}
          </RouterLink>
          <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="mx-action">
            <RouterLink :to="`/pay?guest=1&order_no=${order.order_no}`"><CreditCard /> {{ t('guestOrders.payNow') }}</RouterLink>
          </Button>
        </div>
      </div>

      <div v-if="pagination.total_page > 1" class="mt-2 flex items-center justify-center gap-3.5">
        <Button type="button" variant="outline" size="icon" :disabled="loading || pagination.page <= 1" @click="changePage(pagination.page - 1)"><ChevronLeft /></Button>
        <span class="font-mono text-sm tabular-nums">{{ pagination.page }} / {{ pagination.total_page }}</span>
        <Button type="button" variant="outline" size="icon" :disabled="loading || pagination.page >= pagination.total_page" @click="changePage(pagination.page + 1)"><ChevronRight /></Button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight, ClipboardList, Search, Eye, CreditCard } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useGuestOrders } from '../../composables/useGuestOrders'

const { t } = useI18n()

const {
  savedAuth, email, orderPassword, orderNo, loading, error, orders, pagination,
  hasSavedAuth, clearSaved, handleSearch, emptyMessage, changePage,
  statusLabel, statusVariant, formatMoney, formatDiscountMoney, hasDiscountAmount, hasDiscount, formatDate,
} = useGuestOrders()
</script>
