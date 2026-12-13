<template>
  <div class="grid gap-[18px]">
    <!-- 子订单（含卡密） -->
    <section v-if="order.children && order.children.length > 0" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.childOrdersTitle') }}</h2>
      <div class="grid gap-4">
        <div v-for="child in order.children" :key="child.id" class="rounded-md border border-border bg-secondary/40 p-4">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div>
              <div class="font-mono text-[12.5px] text-muted-foreground">{{ t('orderDetail.childOrderNo') }}：{{ child.order_no }}</div>
              <div class="font-mono text-[12.5px] text-muted-foreground tabular-nums">{{ t('orderDetail.childOrderAmount') }}：{{ formatMoney(child.total_amount, child.currency || order.currency) }}</div>
            </div>
            <Badge :variant="statusVariant(resolvedChildStatus(child))" size="sm">{{ statusLabel(resolvedChildStatus(child)) }}</Badge>
          </div>

          <h3 class="mx-label-dim my-2.5 mt-4">{{ t('orderDetail.childItemsTitle') }}</h3>
          <div v-if="child.items && child.items.length" class="grid">
            <VaultOrderItem v-for="(item, cidx) in child.items" :key="cidx" :item="item" :currency="child.currency || order.currency" />
          </div>
          <div v-else class="text-[13px] text-muted-foreground">{{ t('orderDetail.noItems') }}</div>

          <div class="mt-3.5 border-t border-border pt-3.5">
            <VaultOrderFulfillment
              v-if="child.fulfillment"
              :title="t('orderDetail.childFulfillmentTitle')"
              :fulfillment="child.fulfillment"
              :items="child.items"
              :order-no="child.order_no || order.order_no"
              :downloading="fulfillmentDownloading"
              @download="emit('download', $event)"
            />
            <div v-else class="text-[13px] text-muted-foreground">{{ t('orderDetail.childFulfillmentEmpty') }}</div>
          </div>
        </div>
      </div>
    </section>

    <!-- 主订单发货（含卡密） -->
    <section v-if="order.fulfillment" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.fulfillmentTitle') }}</h2>
      <VaultOrderFulfillment
        :fulfillment="order.fulfillment"
        :items="order.items"
        :order-no="order.order_no"
        :downloading="fulfillmentDownloading"
        @download="emit('download', $event)"
      />
    </section>

    <!-- 商品 -->
    <section class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.itemsTitle') }}</h2>
      <div v-if="order.items && order.items.length > 0" class="grid">
        <VaultOrderItem v-for="(item, idx) in order.items" :key="idx" :item="item" :currency="order.currency" />
      </div>
      <div v-else class="text-[13px] text-muted-foreground">{{ t('orderDetail.noItems') }}</div>
    </section>

    <!-- 金额明细 -->
    <section class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.amountTitle') }}</h2>
      <div class="grid gap-3 grid-cols-[repeat(auto-fill,minmax(180px,1fr))]">
        <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.amountOriginal') }}</div>
          <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(order.original_amount, order.currency) }}</div>
        </div>
        <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.amountDiscount') }}</div>
          <div class="mx-stat-value mt-1.5 text-[15px] font-bold" :class="{ 'text-danger': hasDiscountAmount(order.discount_amount) }">{{ formatDiscountMoney(order.discount_amount, order.currency) }}</div>
        </div>
        <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.amountTotal') }}</div>
          <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(order.total_amount, order.currency) }}</div>
        </div>
        <template v-if="variant === 'user'">
          <!-- 金额按状态取值：pending 显示待付（online_due_amount），其余显示库里的真实已付 -->
          <!-- 唯一判据是「字段有没有值」：null=不适用不显示，0.00=钱包已全额抵扣 -->
          <div v-if="hasDueAmount" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountDue') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(order.online_due_amount, order.currency) }}</div>
            <div v-if="hasAmount(order.wallet_paid_amount)" class="mt-1 text-xs text-muted-foreground">
              {{ t('orderDetail.amountDueWithWallet', { wallet: formatMoney(order.wallet_paid_amount, order.currency) }) }}
            </div>
          </div>
          <div v-else-if="isDueSettledByWallet" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountDue') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ t('orderDetail.amountWalletFullyPaid') }}</div>
          </div>
          <div v-else-if="hasAmount(order.online_paid_amount)" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountOnlinePaid') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(order.online_paid_amount, order.currency) }}</div>
          </div>
          <div v-else-if="hasAmount(order.wallet_paid_amount)" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountOnlinePaid') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ t('orderDetail.amountWalletFullyPaid') }}</div>
          </div>
          <div v-if="hasAmount(order.refunded_amount)" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountRefunded') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(order.refunded_amount, order.currency) }}</div>
          </div>
        </template>
        <div v-if="hasDiscountAmount(order.member_discount_amount)" <div class="rounded-md border border-warning/40 bg-warning/10 px-3.5 py-3 text-warning">>
          <div class="mx-label-dim text-warning">{{ t('orderDetail.amountMemberDiscount') }}</div>
          <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatDiscountMoney(order.member_discount_amount, order.currency) }}</div>
        </div>
        <div v-if="hasDiscountAmount(order.wholesale_discount_amount)" <div class="rounded-md border border-info/40 bg-info/10 px-3.5 py-3 text-info">>
          <div class="mx-label-dim text-info">{{ t('orderDetail.amountWholesaleDiscount') }}</div>
          <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatDiscountMoney(order.wholesale_discount_amount, order.currency) }}</div>
        </div>
      </div>
    </section>

    <!-- 退款记录 -->
    <section v-if="showRefundRecordsCard" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.refundRecordsTitle') }}</h2>
      <div v-if="refundRecords.length > 0" class="overflow-hidden rounded-md border border-border">
        <div class="mx-label-dim grid grid-cols-[1.2fr_1fr_1.6fr] gap-3 bg-secondary px-3.5 py-2.5 max-[640px]:hidden">
          <span>{{ t('orderDetail.refundRecordTime') }}</span>
          <span>{{ t('orderDetail.refundRecordAmount') }}</span>
          <span>{{ t('orderDetail.refundRecordReason') }}</span>
        </div>
        <div v-for="(record, idx) in refundRecords" :key="`refund-${idx}`" class="grid grid-cols-[1.2fr_1fr_1.6fr] gap-3 border-t border-border px-3.5 py-2.5 font-mono text-[12.5px] max-[640px]:grid-cols-1 max-[640px]:gap-1">
          <span class="text-muted-foreground">{{ formatDate(record.created_at) }}</span>
          <span class="tabular-nums text-right">{{ formatMoney(record.amount, record.currency || order.currency) }}</span>
          <span class="whitespace-pre-wrap break-words text-muted-foreground">{{ refundReasonText(record.remark) }}</span>
        </div>
      </div>
      <div v-else class="text-[13px] text-muted-foreground">{{ t('orderDetail.refundRecordsEmpty') }}</div>
    </section>

    <!-- 买家留言：纯文本插值展示，禁止 v-html（访客输入，非运营富文本） -->
    <section v-if="order.buyer_note" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.buyerNoteTitle') }}</h2>
      <div class="whitespace-pre-wrap break-words rounded-md border border-border bg-secondary px-3.5 py-3 text-[13px] leading-relaxed">{{ order.buyer_note }}</div>
    </section>

    <!-- 时间信息 -->
    <section v-if="showTimeCard" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <h2 class="mb-[18px] flex items-center gap-3 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('orderDetail.timeTitle') }}</h2>
      <div class="grid gap-3 grid-cols-[repeat(auto-fill,minmax(180px,1fr))]">
        <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.createdAtLabel') }}</div>
          <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(order.created_at) }}</div>
        </div>
        <div v-if="order.paid_at" class="rounded-md border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.paidAtLabel') }}</div>
          <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(order.paid_at) }}</div>
        </div>
        <div v-if="order.expires_at" class="rounded-md border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.expiresAtLabel') }}</div>
          <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(order.expires_at) }}</div>
        </div>
        <div v-if="order.canceled_at" class="rounded-md border bg-secondary px-3.5 py-3">
          <div class="mx-label-dim">{{ t('orderDetail.canceledAtLabel') }}</div>
          <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(order.canceled_at) }}</div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, toRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import VaultOrderItem from './VaultOrderItem.vue'
import VaultOrderFulfillment from './VaultOrderFulfillment.vue'
import { useOrderDisplayHelpers } from '../../../composables/useOrderDisplayHelpers'

const props = defineProps<{
  order: any
  variant: 'user' | 'guest'
  fulfillmentDownloading: boolean
}>()

const emit = defineEmits<{
  (e: 'download', orderNo: string): void
}>()

const { t } = useI18n()

const {
  showTimeCard, showRefundRecordsCard, refundRecords, resolvedChildStatus,
  statusLabel, statusVariant, formatDate, refundReasonText,
  formatMoney, formatDiscountMoney, hasDiscountAmount, hasAmount,
} = useOrderDisplayHelpers(toRef(props, 'order'))

// 「字段有无值」是唯一判据：null=不适用；0.00=适用且钱包全额抵扣。
const isDueApplicable = computed(() => props.order?.online_due_amount !== null && props.order?.online_due_amount !== undefined)
const hasDueAmount = computed(() => isDueApplicable.value && hasAmount(props.order?.online_due_amount))
const isDueSettledByWallet = computed(() => isDueApplicable.value && !hasAmount(props.order?.online_due_amount))
</script>
