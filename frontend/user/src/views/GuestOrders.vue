<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <div class="mb-8">
        <p class="mx-label">{{ t('guestOrders.title') }}</p>
        <h1 class="mt-2 flex items-center gap-3 text-3xl font-black tracking-tight text-foreground">
          <ClipboardList class="h-7 w-7 text-primary" />
          {{ t('guestOrders.title') }}
        </h1>
        <p class="mt-2 text-sm text-muted-foreground">{{ t('guestOrders.subtitle') }}</p>
        <hr class="mx-divider mt-6" />
      </div>

      <div class="mx-panel mx-corner mb-8 p-6">
        <div v-if="hasSavedAuth"
          class="mb-4 flex flex-col gap-3 rounded-sm border border-border px-4 py-3 font-mono text-[11px] tracking-tight text-muted-foreground md:flex-row md:items-center md:justify-between">
          <span>{{ t('guestOrders.savedHint', { email: savedAuth.email || '-' }) }}</span>
          <Button type="button" variant="link" class="h-auto p-0 font-mono text-[11px] uppercase tracking-[0.12em] text-muted-foreground hover:text-primary" @click="clearSaved">
            {{ t('guestOrders.clearSaved') }}
          </Button>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-4 gap-4">
          <Input v-model="email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
          <Input v-model="orderPassword" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
          <Input v-model="orderNo" type="text" class="h-11" :placeholder="t('guestOrders.orderNoPlaceholder')" />
          <Button @click="handleSearch" :disabled="loading" class="mx-action h-11 px-6 font-bold">
            <Search class="h-4 w-4" />
            {{ loading ? t('guestOrders.searching') : t('guestOrders.search') }}
          </Button>
        </div>
        <p class="mt-3 font-mono text-[11px] tracking-tight text-muted-foreground">{{ t('guestOrders.tip') }}</p>
        <Alert v-if="error" variant="destructive" class="mt-4">
          <AlertDescription class="font-mono text-[11px] tracking-tight">{{ error }}</AlertDescription>
        </Alert>
      </div>

      <EmptyState
        v-if="orders.length === 0 && !loading"
        icon="order"
        :description="emptyMessage"
      />

      <div v-else class="space-y-4">
        <div v-for="order in orders" :key="order.order_no"
          class="mx-panel flex flex-col gap-4 p-6 transition-colors hover:border-primary/40 md:flex-row md:items-center md:justify-between">
          <div>
            <div class="font-mono text-xs text-muted-foreground">{{ t('orders.orderNo') }}：{{ order.order_no }}</div>
            <div class="mx-stat-value mt-1 text-lg font-bold text-foreground">{{ formatMoney(order.total_amount,
              order.currency) }}</div>
            <div v-if="hasDiscount(order)" class="mt-1 font-mono text-xs text-muted-foreground">
              <span v-if="hasDiscountAmount(order.discount_amount)" class="text-danger">
                {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(order.discount_amount, order.currency) }}
              </span>
              <span v-if="hasDiscountAmount(order.promotion_discount_amount)" class="ml-2 text-danger">
                {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(order.promotion_discount_amount,
                  order.currency) }}
              </span>
            </div>
            <div class="mt-1 font-mono text-xs tabular-nums text-muted-foreground">{{ formatDate(order.created_at) }}</div>
          </div>
          <div class="flex items-center gap-3">
            <Badge :variant="statusVariant(order.status)" size="sm">
              {{ statusLabel(order.status) }}
            </Badge>
            <RouterLink
              :to="{ name: 'guest-order-detail', params: { order_no: order.order_no } }"
              :class="buttonVariants({ variant: 'outline', size: 'sm' })"
            >
              <Eye class="h-4 w-4 opacity-60" />
              {{ t('guestOrders.viewDetails') }}
            </RouterLink>
            <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="mx-action">
              <router-link :to="`/pay?guest=1&order_no=${order.order_no}`">
                <CreditCard class="h-4 w-4" />
                {{ t('guestOrders.payNow') }}
              </router-link>
            </Button>
          </div>
        </div>
      </div>

      <PaginationNav
        :current-page="pagination.page"
        :total-pages="pagination.total_page"
        :loading="loading"
        @change-page="changePage"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ClipboardList, Search, Eye, CreditCard } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button, buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import EmptyState from '../components/EmptyState.vue'
import PaginationNav from '../components/PaginationNav.vue'
import { useGuestOrders } from '../composables/useGuestOrders'

const { t } = useI18n()

const {
  savedAuth, email, orderPassword, orderNo, loading, error, orders, pagination,
  hasSavedAuth, clearSaved, handleSearch, emptyMessage, changePage,
  statusLabel, statusVariant, formatMoney, formatDiscountMoney, hasDiscountAmount, hasDiscount, formatDate,
} = useGuestOrders()
</script>
