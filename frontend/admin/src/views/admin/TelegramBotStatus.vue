<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminTelegramBotRuntimeStatus } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/utils/format'
import { Wifi, WifiOff, RefreshCw } from 'lucide-vue-next'

const { t } = useI18n()

const loading = ref(false)
const runtimeStatus = ref<AdminTelegramBotRuntimeStatus | null>(null)

const isConnected = computed(() => {
  if (!runtimeStatus.value) return false
  return runtimeStatus.value.connected === true
})

const fetchRuntimeStatus = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getTelegramBotRuntimeStatus()
    runtimeStatus.value = res.data?.data ?? null
  } catch {
    runtimeStatus.value = null
  } finally {
    loading.value = false
  }
}

const formatRuntimeDate = (value: unknown) => {
  if (typeof value !== 'string' || !value) return '-'
  return formatDate(value) || '-'
}

const formatWebhookStatus = (value?: string) => {
  if (!value) return '-'
  const normalized = value.trim().toLowerCase()
  if (['active', 'enabled', 'connected', 'ok'].includes(normalized)) {
    return t('telegramBot.status.webhookStatusActive')
  }
  if (['inactive', 'disabled', 'disconnected'].includes(normalized)) {
    return t('telegramBot.status.webhookStatusInactive')
  }
  return value
}

const formatLicenseStatus = (value?: string) => {
  if (!value) return t('telegramBot.status.licenseStatusUnknown')
  const normalized = value.trim().toLowerCase()
  if (normalized === 'active') return t('telegramBot.status.licenseStatusActive')
  if (normalized === 'expired') return t('telegramBot.status.licenseStatusExpired')
  if (normalized === 'revoked') return t('telegramBot.status.licenseStatusRevoked')
  if (normalized === 'suspended') return t('telegramBot.status.licenseStatusSuspended')
  if (normalized === 'inactive') return t('telegramBot.status.licenseStatusInactive')
  return value
}

const getLicenseBadgeVariant = (value?: string) => {
  const normalized = value?.trim().toLowerCase()
  if (normalized === 'active') return 'default'
  if (normalized === 'expired' || normalized === 'revoked' || normalized === 'suspended') return 'destructive'
  return 'secondary'
}

const getLicenseBadgeClass = (value?: string) => {
  const variant = getLicenseBadgeVariant(value)
  if (variant === 'default') return 'border-success/30 bg-success/10 text-success'
  if (variant === 'destructive') return 'border-destructive/30 bg-destructive/10 text-destructive'
  return 'border-border bg-muted/40 text-muted-foreground'
}

const formatWarning = (value: string) => {
  const normalized = value.trim().toLowerCase()
  if (normalized === 'license_lease_expiring_soon') {
    return t('telegramBot.status.warningLeaseExpiringSoon')
  }
  if (normalized === 'license_lease_expired') {
    return t('telegramBot.status.warningLeaseExpired')
  }
  return value
}

onMounted(() => {
  fetchRuntimeStatus()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="space-y-1.5">
        <div class="mx-label">{{ t('admin.navItems.telegramBotStatus') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.status.title') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.status.subtitle') }}</p>
      </div>
      <Button variant="outline" size="sm" class="w-full rounded-none sm:w-auto" :disabled="loading" @click="fetchRuntimeStatus">
        <RefreshCw class="mr-2 h-4 w-4" :class="{ 'animate-spin': loading }" />
        {{ t('telegramBot.overview.refreshStatus') }}
      </Button>
    </div>

    <div class="mx-panel flex flex-col gap-3 p-5 sm:flex-row sm:items-center sm:justify-between">
      <div class="space-y-1">
        <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.status.connectionStatus') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.status.connectionStatusDesc') }}</p>
      </div>
      <Badge
        variant="outline"
        class="w-fit"
        :class="isConnected ? 'border-success/30 bg-success/10 text-success' : 'border-border bg-muted/40 text-muted-foreground'"
      >
        <component :is="isConnected ? Wifi : WifiOff" class="mr-1 h-3 w-3" />
        {{ isConnected ? t('telegramBot.overview.connected') : t('telegramBot.overview.notConnected') }}
      </Badge>
    </div>

    <template v-if="runtimeStatus">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.connected') }}</p>
          <div class="mt-2">
            <Badge
              variant="outline"
              :class="isConnected ? 'border-success/30 bg-success/10 text-success' : 'border-destructive/30 bg-destructive/10 text-destructive'"
            >
              {{ isConnected ? t('telegramBot.overview.connected') : t('telegramBot.overview.notConnected') }}
            </Badge>
          </div>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.botVersion') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ runtimeStatus.bot_version || '-' }}</p>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.webhookStatus') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ formatWebhookStatus(runtimeStatus.webhook_status) }}</p>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.configVersion') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ runtimeStatus.config_version ?? '-' }}</p>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.lastSeenAt') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ formatRuntimeDate(runtimeStatus.last_seen_at) }}</p>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.lastConfigSyncAt') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ formatRuntimeDate(runtimeStatus.last_config_sync_at) }}</p>
        </div>
        <div class="mx-panel p-4 md:col-span-2">
          <p class="mx-label-dim">{{ t('telegramBot.status.machineCode') }}</p>
          <p class="mt-2 break-all font-mono text-sm text-foreground">{{ runtimeStatus.machine_code || '-' }}</p>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.licenseStatusLabel') }}</p>
          <div class="mt-2">
            <Badge variant="outline" :class="getLicenseBadgeClass(runtimeStatus.license_status)">
              {{ formatLicenseStatus(runtimeStatus.license_status) }}
            </Badge>
          </div>
        </div>
        <div class="mx-panel p-4">
          <p class="mx-label-dim">{{ t('telegramBot.status.licenseExpiresAt') }}</p>
          <p class="mx-stat-value mt-2 text-2xl font-semibold text-foreground">{{ formatRuntimeDate(runtimeStatus.license_expires_at) }}</p>
        </div>
        <div class="mx-panel p-4 md:col-span-2 xl:col-span-3">
          <p class="mx-label-dim">{{ t('telegramBot.status.licenseWarnings') }}</p>
          <div v-if="runtimeStatus.warnings?.length" class="mt-3 flex flex-wrap gap-2">
            <Badge
              v-for="warning in runtimeStatus.warnings"
              :key="warning"
              variant="outline"
              class="border-warning/30 bg-warning/10 text-warning"
            >
              {{ formatWarning(warning) }}
            </Badge>
          </div>
          <p v-else class="mt-2 font-mono text-sm text-muted-foreground">{{ t('telegramBot.status.licenseWarningsEmpty') }}</p>
        </div>
      </div>
    </template>

    <div v-else class="mx-panel border-dashed p-6 text-center">
      <WifiOff class="mx-auto mb-3 h-10 w-10 text-muted-foreground" />
      <p class="mx-label-dim">{{ t('telegramBot.overview.notConnectedHint') }}</p>
    </div>
  </div>
</template>

<style scoped>
/* MXAI: 直角发丝描边 + 主色 focus */
input,
textarea,
[role='combobox'] {
  border-radius: 0;
}
input:focus-visible,
textarea:focus-visible,
[role='combobox']:focus-visible {
  border-color: hsl(var(--primary) / 0.6);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.35);
}
</style>
