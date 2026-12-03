<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <div class="my-5 flex items-start justify-between gap-4">
      <div>
        <p class="mx-label">{{ t('rechargeOrder.title') }}</p>
        <h1 class="mb-1.5 mt-2.5 text-[34px] font-extrabold tracking-[-0.02em]">{{ t('rechargeOrder.title') }}</h1>
        <p class="text-muted-foreground">{{ t('rechargeOrder.subtitle') }}</p>
        <hr class="mx-divider mt-4" />
      </div>
      <RouterLink class="mt-1 font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground transition-colors hover:text-primary" to="/me/orders">{{ t('rechargeOrder.backList') }}</RouterLink>
    </div>

    <!-- Loading -->
    <div v-if="loading" class="mx-panel rounded-md border border-border bg-card p-[22px]">
      <div class="mb-4 h-5 w-[35%] rounded-sm bg-secondary"></div>
      <div class="h-[180px] rounded-sm bg-secondary"></div>
    </div>

    <!-- 不存在 -->
    <div v-else-if="!recharge" class="my-6 flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p>{{ t('rechargeOrder.notFound') }}</p>
      <Button class="mt-2" size="sm" @click="loadDetail()">{{ t('errorBoundary.retry') }}</Button>
    </div>

    <template v-else>
      <!-- 头部 -->
      <div class="mx-panel mx-corner mb-[18px] flex flex-wrap items-start justify-between gap-[18px] rounded-md border border-border bg-card p-[22px]">
        <div>
          <div class="mx-label-dim">{{ t('personalCenter.wallet.rechargeNoLabel') }}</div>
          <div class="mx-stat-value mt-1 font-bold">{{ recharge.recharge_no }}</div>
          <div class="mt-1.5 font-mono text-[12px] text-muted-foreground">{{ t('rechargeOrder.createdAtLabel') }}：{{ formatDate(recharge.created_at) }}</div>
        </div>
        <div>
          <div class="mx-label-dim">{{ t('rechargeOrder.rechargeAmount') }}</div>
          <div class="mx-stat-value mt-1 text-2xl font-extrabold">{{ formatMoney(recharge.amount, recharge.currency) }}</div>
        </div>
        <Badge :variant="rechargeStatusVariant(recharge.status)">{{ rechargeStatusText(recharge.status) }}</Badge>
      </div>

      <!-- 金额明细 -->
      <section class="mx-panel mb-[18px] rounded-md border border-border bg-card p-[22px]">
        <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('rechargeOrder.amountTitle') }}</h2>
        <div class="grid gap-3 grid-cols-[repeat(auto-fill,minmax(180px,1fr))]">
          <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('rechargeOrder.rechargeAmount') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(recharge.amount, recharge.currency) }}</div>
          </div>
          <div v-if="customerFeeApplied" class="rounded-md border border-warning/40 bg-secondary px-3.5 py-3 text-warning">
            <div class="mx-label-dim text-warning">{{ t('payment.feeAmountLabel') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(recharge.fee_amount, recharge.currency) }}</div>
          </div>
          <div class="rounded-md border border-primary bg-secondary px-3.5 py-3 text-primary">
            <div class="mx-label-dim text-primary">{{ t('personalCenter.wallet.payAmountLabel') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(recharge.payable_amount, recharge.currency) }}</div>
          </div>
          <div v-if="Number(recharge.refunded_amount) > 0" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('orderDetail.amountRefunded') }}</div>
            <div class="mx-stat-value mt-1.5 text-[15px] font-bold">{{ formatMoney(recharge.refunded_amount, recharge.currency) }}</div>
          </div>
        </div>
      </section>

      <!-- 时间 -->
      <section class="mx-panel mb-[18px] rounded-md border border-border bg-card p-[22px]">
        <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('rechargeOrder.timeTitle') }}</h2>
        <div class="grid gap-3 grid-cols-[repeat(auto-fill,minmax(180px,1fr))]">
          <div class="rounded-md border border-border bg-secondary px-3.5 py-3">
            <div class="mx-label-dim">{{ t('rechargeOrder.createdAtLabel') }}</div>
            <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(recharge.created_at) }}</div>
          </div>
          <div v-if="recharge.paid_at" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="text-xs text-muted-foreground">{{ t('rechargeOrder.paidAtLabel') }}</div>
            <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(recharge.paid_at) }}</div>
          </div>
          <div v-if="payment?.expires_at" class="rounded-md border bg-secondary px-3.5 py-3">
            <div class="text-xs text-muted-foreground">{{ t('payment.expiresAt') }}</div>
            <div class="mt-1.5 font-mono text-[13px] font-semibold">{{ formatDate(payment.expires_at) }}</div>
          </div>
        </div>
      </section>

      <!-- 备注 -->
      <section v-if="recharge.remark" class="mx-panel mb-[18px] rounded-md border border-border bg-card p-[22px]">
        <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('rechargeOrder.remarkLabel') }}</h2>
        <p class="text-muted-foreground">{{ recharge.remark }}</p>
      </section>

      <!-- 支付区域 -->
      <section v-if="isPending" class="mx-panel mb-[18px] rounded-md border border-border bg-card p-[22px]">
        <h2 class="mb-[18px] flex items-center gap-2.5 text-[19px] font-bold"><span class="h-5 w-[5px] flex-none bg-primary"></span>{{ t('rechargeOrder.paymentTitle') }}</h2>
        <div class="mb-3.5 text-[13px] text-muted-foreground">{{ t('personalCenter.wallet.pendingHint') }}</div>
        <div class="grid gap-[18px] md:grid-cols-2">
          <div v-if="showQRCode" class="flex flex-col items-center rounded-md border border-border bg-secondary p-5 text-center">
            <div class="mx-label-dim mb-3">{{ t('payment.qrTitle') }}</div>
            <div class="aspect-square w-full max-w-[220px] overflow-hidden rounded-sm border border-border bg-white p-2"><img :src="qrImageUrl" alt="Recharge QR" class="h-full w-full object-contain" /></div>
            <div v-if="qrUsingPayLinkFallback" class="mt-3 font-mono text-[12px] text-muted-foreground">{{ t('payment.qrFallbackHint') }}</div>
          </div>
          <div class="rounded-md border border-border p-[18px]">
            <div v-if="hasCryptoPaymentDetails" class="grid gap-2 rounded-md border border-border p-3">
              <div v-for="item in cryptoPaymentDetails" :key="item.key" class="flex justify-between gap-3 border-b border-border pb-1.5 last:border-b-0 last:pb-0">
                <span class="flex-none text-xs text-muted-foreground">{{ item.label }}</span>
                <span class="break-all text-right font-mono text-[12.5px] font-semibold text-foreground">{{ item.value }}<span v-if="item.detail" class="text-muted-foreground"> ({{ item.detail }})</span></span>
              </div>
              <div v-if="cryptoWalletAddress" class="flex items-center justify-end gap-2 pt-1.5">
                <Button type="button" variant="outline" size="sm" @click="handleCopyWalletAddress">{{ t('payment.copyWalletAddress') }}</Button>
                <span v-if="walletAddressCopied" class="font-mono text-[11.5px] text-info">{{ t('payment.copied') }}</span>
              </div>
            </div>
            <div class="mt-3.5 flex flex-wrap gap-2.5">
              <Button v-if="payLink" type="button" variant="outline" size="sm" @click="handleOpenPayLink">{{ t('payment.openPayLink') }}</Button>
              <Button type="button" size="sm" class="mx-action" :disabled="checkingPayment" @click="checkPayment">
                {{ checkingPayment ? t('personalCenter.wallet.checkingPayStatus') : t('personalCenter.wallet.checkPayStatus') }}
              </Button>
            </div>
            <div v-if="showTelegramPayHint" class="mt-3 font-mono text-[12px] text-muted-foreground">{{ t('payment.telegramExternalHint') }}</div>
          </div>
        </div>
      </section>

      <!-- 成功 -->
      <section v-if="recharge.status === 'success'" class="mx-panel mb-[18px] flex items-center gap-3 rounded-md border border-info/50 bg-card p-[22px]">
        <CheckCircle2 class="h-[26px] w-[26px] flex-none text-info" />
        <p class="font-mono text-[13px] font-bold text-foreground">{{ t('personalCenter.wallet.rechargeSuccess') }}</p>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { AlertCircle, CheckCircle2 } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useRechargeOrderDetail } from '../../composables/useRechargeOrderDetail'

const { t } = useI18n()

const {
  loading, checkingPayment, recharge, payment, walletAddressCopied, qrImageUrl,
  isPending, payLink, showTelegramPayHint, qrUsingPayLinkFallback, showQRCode,
  cryptoWalletAddress, cryptoPaymentDetails, hasCryptoPaymentDetails, customerFeeApplied,
  rechargeStatusText, rechargeStatusVariant, formatMoney, formatDate,
  loadDetail, checkPayment, handleOpenPayLink, handleCopyWalletAddress,
} = useRechargeOrderDetail()
</script>
