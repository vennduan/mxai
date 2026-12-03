<template>
  <div v-if="props.channels.length > 0" class="grid grid-cols-1 md:grid-cols-2 gap-3">
    <button v-for="channel in props.channels" :key="channel.id"
      :disabled="isDisabled(channel)"
      :title="isDisabled(channel) ? channelHint(channel) : ''"
      @click="handleSelect(channel)"
      class="text-left rounded-sm border p-4 transition-all duration-200 disabled:cursor-not-allowed disabled:opacity-60"
      :class="props.modelValue === channel.id && !isDisabled(channel)
        ? 'border-primary/50 bg-primary/10'
        : 'bg-card border-border hover:border-primary/40 hover:bg-secondary'">
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-2 min-w-0">
          <img v-if="channel.icon" :src="getImageUrl(channel.icon)" loading="lazy" class="h-5 w-5 object-contain shrink-0" />
          <div class="text-foreground font-medium truncate">{{ channel.name }}</div>
        </div>
        <Badge v-if="props.modelValue === channel.id && !isDisabled(channel)" variant="accent" size="xs">
          {{ t('payment.selected') }}
        </Badge>
      </div>
      <div v-if="channel.fee_policy === 'customer_surcharge'" class="mt-2 font-mono text-[11px] uppercase tracking-[0.12em] text-warning">
        <span class="mx-label-dim">{{ t('payment.feeLabel') }}</span><span class="ml-1.5 font-sans normal-case tracking-normal">{{ customerFeeDescription(channel) }}</span>
      </div>
      <div v-if="isDisabled(channel)" class="mt-2 font-mono text-[11px] uppercase tracking-[0.12em] text-warning">
        <span class="font-sans normal-case tracking-normal">{{ channelHint(channel) }}</span>
      </div>
    </button>
  </div>
  <div v-else-if="props.showBalanceOption" class="text-sm text-muted-foreground">
    {{ t('payment.channelEmptyUseBalance') }}
  </div>
  <div v-else class="text-sm text-muted-foreground">
    {{ t('payment.channelEmpty') }}
  </div>
</template>


<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { getImageUrl } from '../../utils/image'
import { Badge } from '@/components/ui/badge'

const emit = defineEmits<{
  'update:modelValue': [value: number]
}>()

const { t } = useI18n()

const props = defineProps<{
  channels: any[]
  modelValue: number | null
  showBalanceOption: boolean
  isChannelDisabledForAmount?: (channel?: any) => boolean
  channelAmountLimitHint?: (channel?: any) => string
}>()

const isDisabled = (channel?: any) => {
  if (!props.isChannelDisabledForAmount) return false
  return Boolean(props.isChannelDisabledForAmount(channel))
}

const channelHint = (channel?: any) => {
  if (!props.channelAmountLimitHint) return ''
  return String(props.channelAmountLimitHint(channel) || '')
}

const customerFeeDescription = (channel?: any) => {
  const parts: string[] = []
  const rate = Number(channel?.fee_rate || 0)
  const fixed = Number(channel?.fixed_fee || 0)
  if (rate > 0) parts.push(`${rate.toFixed(2)}%`)
  if (fixed > 0) parts.push(fixed.toFixed(2))
  return parts.join(' + ') || t('payment.feeFree')
}

const handleSelect = (channel?: any) => {
  if (!channel || isDisabled(channel)) return
  const id = Number(channel.id)
  if (!Number.isFinite(id) || id <= 0) return
  emit('update:modelValue', id)
}
</script>
