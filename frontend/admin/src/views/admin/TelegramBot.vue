<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminTelegramBotRuntimeStatus } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/utils/format'
import { Bot, ExternalLink, Wifi, WifiOff, RefreshCw, Send, KeyRound, ShieldAlert } from 'lucide-vue-next'

const LICENSE_PURCHASE_URL = 'https://dujiao-next.com/services/telegram-bot'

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

const formatWarnings = (warnings?: string[]) => {
  if (!warnings?.length) return t('telegramBot.status.licenseWarningsEmpty')
  return warnings
    .map((warning) => {
      const normalized = warning.trim().toLowerCase()
      if (normalized === 'license_lease_expiring_soon') {
        return t('telegramBot.status.warningLeaseExpiringSoon')
      }
      if (normalized === 'license_lease_expired') {
        return t('telegramBot.status.warningLeaseExpired')
      }
      return warning
    })
    .join(' / ')
}

onMounted(() => {
  fetchRuntimeStatus()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="space-y-1.5">
        <div class="mx-label">{{ t('admin.navItems.telegramBotOverview') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.overview.title') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.overview.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button variant="outline" size="sm" class="w-full rounded-none sm:w-auto" :disabled="loading" @click="fetchRuntimeStatus">
          <RefreshCw class="mr-2 h-4 w-4" :class="{ 'animate-spin': loading }" />
          {{ t('telegramBot.overview.refreshStatus') }}
        </Button>
        <Button class="w-full rounded-none sm:w-auto" as-child>
          <RouterLink to="/telegram-bot/broadcasts/create">
            <Send class="mr-2 h-4 w-4" />
            {{ t('telegramBot.overview.createBroadcast') }}
          </RouterLink>
        </Button>
      </div>
    </div>

    <!-- License Purchase Notice -->
    <div class="mx-panel border-warning/30 bg-warning/5">
      <div class="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
        <div class="flex items-start gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-warning/10 text-warning">
            <KeyRound class="h-5 w-5" />
          </div>
          <div class="space-y-1.5">
            <p class="mx-label text-warning">{{ t('telegramBot.licensePurchase.title') }}</p>
            <p class="text-sm text-muted-foreground">{{ t('telegramBot.licensePurchase.desc') }}</p>
            <p class="flex items-start gap-1.5 text-xs text-destructive">
              <ShieldAlert class="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span>{{ t('telegramBot.licensePurchase.securityNote') }}</span>
            </p>
          </div>
        </div>
        <Button as-child size="sm" class="w-full rounded-none sm:w-auto">
          <a :href="LICENSE_PURCHASE_URL" target="_blank" rel="noopener noreferrer">
            {{ t('telegramBot.licensePurchase.action') }}
            <ExternalLink class="ml-1.5 h-3.5 w-3.5" />
          </a>
        </Button>
      </div>
    </div>

    <!-- Connection Status Card -->
    <div class="mx-panel">
      <div class="flex flex-col gap-3 border-b border-border p-5 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex items-center gap-3">
          <Bot class="h-8 w-8 text-primary" />
          <div class="space-y-1">
            <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.overview.connectionTitle') }}</h2>
            <p class="text-sm text-muted-foreground">{{ t('telegramBot.overview.connectionDesc') }}</p>
          </div>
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
      <div class="p-5">
        <div v-if="isConnected && runtimeStatus" class="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.botVersion') }}</p>
            <p class="font-mono text-sm text-foreground">{{ runtimeStatus.bot_version || '-' }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.webhookStatus') }}</p>
            <p class="font-mono text-sm text-foreground">{{ formatWebhookStatus(runtimeStatus.webhook_status) }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.lastSeenAt') }}</p>
            <p class="font-mono text-sm text-foreground">{{ formatRuntimeDate(runtimeStatus.last_seen_at) }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.configVersion') }}</p>
            <p class="font-mono text-sm text-foreground">{{ runtimeStatus.config_version ?? '-' }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.machineCode') }}</p>
            <p class="break-all font-mono text-sm text-foreground">{{ runtimeStatus.machine_code || '-' }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.licenseStatusLabel') }}</p>
            <p class="font-mono text-sm text-foreground">{{ formatLicenseStatus(runtimeStatus.license_status) }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.licenseExpiresAt') }}</p>
            <p class="font-mono text-sm text-foreground">{{ formatRuntimeDate(runtimeStatus.license_expires_at) }}</p>
          </div>
          <div class="rounded-sm border border-border bg-muted/10 px-4 py-3 md:col-span-2 xl:col-span-3">
            <p class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.status.licenseWarnings') }}</p>
            <p class="font-mono text-sm text-foreground">{{ formatWarnings(runtimeStatus.warnings) }}</p>
          </div>
        </div>
        <div v-else class="rounded-sm border border-dashed border-border p-6 text-center">
          <WifiOff class="mx-auto mb-3 h-10 w-10 text-muted-foreground" />
          <p class="mx-label-dim">{{ t('telegramBot.overview.notConnectedHint') }}</p>
          <p class="mt-2 text-xs text-muted-foreground">{{ t('telegramBot.overview.notConnectedDesc') }}</p>
        </div>
      </div>
    </div>

    <!-- Feature Overview -->
    <div class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
      <div class="mx-panel flex flex-col p-5">
        <p class="mx-label">{{ t('telegramBot.overview.featureBasicSettings') }}</p>
        <p class="mt-2 flex-1 text-sm text-muted-foreground">{{ t('telegramBot.overview.featureBasicSettingsDesc') }}</p>
        <Button variant="link" class="mt-3 px-0 font-mono uppercase tracking-wider" as-child>
          <RouterLink to="/telegram-bot/settings">
            {{ t('telegramBot.overview.goToSettings') }}
            <ExternalLink class="ml-1 h-3 w-3" />
          </RouterLink>
        </Button>
      </div>
      <div class="mx-panel flex flex-col p-5">
        <p class="mx-label">{{ t('telegramBot.overview.featureConnectionStatus') }}</p>
        <p class="mt-2 flex-1 text-sm text-muted-foreground">{{ t('telegramBot.overview.featureConnectionStatusDesc') }}</p>
        <Button variant="link" class="mt-3 px-0 font-mono uppercase tracking-wider" as-child>
          <RouterLink to="/telegram-bot/status">
            {{ t('telegramBot.overview.goToStatus') }}
            <ExternalLink class="ml-1 h-3 w-3" />
          </RouterLink>
        </Button>
      </div>
      <div class="mx-panel flex flex-col p-5">
        <p class="mx-label">{{ t('telegramBot.overview.featureChannelClients') }}</p>
        <p class="mt-2 flex-1 text-sm text-muted-foreground">{{ t('telegramBot.overview.featureChannelClientsDesc') }}</p>
        <Button variant="link" class="mt-3 px-0 font-mono uppercase tracking-wider" as-child>
          <RouterLink to="/telegram-bot/channel-clients">
            {{ t('telegramBot.overview.goToChannelClients') }}
            <ExternalLink class="ml-1 h-3 w-3" />
          </RouterLink>
        </Button>
      </div>
      <div class="mx-panel flex flex-col p-5">
        <p class="mx-label">{{ t('telegramBot.overview.featureBroadcasts') }}</p>
        <p class="mt-2 flex-1 text-sm text-muted-foreground">{{ t('telegramBot.overview.featureBroadcastsDesc') }}</p>
        <Button variant="link" class="mt-3 px-0 font-mono uppercase tracking-wider" as-child>
          <RouterLink to="/telegram-bot/broadcasts">
            {{ t('telegramBot.overview.goToBroadcasts') }}
            <ExternalLink class="ml-1 h-3 w-3" />
          </RouterLink>
        </Button>
      </div>
    </div>

    <!-- Quick Actions -->
    <div class="mx-panel p-5">
      <p class="mx-label">{{ t('telegramBot.overview.quickActions') }}</p>
      <div class="mt-3 flex flex-col gap-3 sm:flex-row">
        <Button variant="outline" size="sm" class="w-full rounded-none sm:w-auto" :disabled="loading" @click="fetchRuntimeStatus">
          <RefreshCw class="mr-2 h-4 w-4" :class="{ 'animate-spin': loading }" />
          {{ t('telegramBot.overview.refreshStatus') }}
        </Button>
        <Button variant="outline" size="sm" class="w-full rounded-none sm:w-auto" as-child>
          <RouterLink to="/telegram-bot/broadcasts/create">
            <Send class="mr-2 h-4 w-4" />
            {{ t('telegramBot.overview.createBroadcast') }}
          </RouterLink>
        </Button>
      </div>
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
