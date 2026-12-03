<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { AdminTelegramBroadcast } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/utils/format'
import { notifyError } from '@/utils/notify'
import { ArrowLeft, Loader2, Paperclip } from 'lucide-vue-next'

const { t } = useI18n()
const route = useRoute()
const broadcastId = computed(() => Number(route.params.id))

const loading = ref(false)
const broadcast = ref<AdminTelegramBroadcast | null>(null)

const formatRecipientType = (value: string) =>
  value === 'specific' ? t('telegramBot.broadcasts.recipientTypeSpecific') : t('telegramBot.broadcasts.recipientTypeAll')

const formatStatus = (value: string) => {
  const normalized = String(value || '').trim().toLowerCase()
  if (normalized === 'running') return t('telegramBot.broadcasts.statusRunning')
  if (normalized === 'completed') return t('telegramBot.broadcasts.statusCompleted')
  if (normalized === 'failed') return t('telegramBot.broadcasts.statusFailed')
  return t('telegramBot.broadcasts.statusPending')
}

const statusBadgeClass = (value: string) => {
  const normalized = String(value || '').trim().toLowerCase()
  if (normalized === 'running') return 'border-warning/30 bg-warning/10 text-warning'
  if (normalized === 'completed') return 'border-success/30 bg-success/10 text-success'
  if (normalized === 'failed') return 'border-destructive/30 bg-destructive/10 text-destructive'
  return 'border-info/30 bg-info/10 text-info'
}

const fetchBroadcast = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getTelegramBroadcast(broadcastId.value)
    broadcast.value = res.data?.data || null
  } catch {
    notifyError(t('telegramBot.broadcasts.detailLoadFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchBroadcast()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="space-y-1.5">
        <div class="mx-label">{{ t('admin.navItems.telegramBotBroadcasts') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.broadcasts.detailTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.broadcasts.detailSubtitle') }}</p>
      </div>
      <Button variant="outline" class="w-full rounded-none sm:w-auto" as-child>
        <RouterLink to="/telegram-bot/broadcasts">
          <ArrowLeft class="mr-2 h-4 w-4" />
          {{ t('telegramBot.broadcasts.backToList') }}
        </RouterLink>
      </Button>
    </div>

    <div v-if="loading" class="flex justify-center py-20">
      <Loader2 class="h-6 w-6 animate-spin text-muted-foreground" />
    </div>

    <template v-else-if="broadcast">
      <!-- Basic Info -->
      <div class="mx-panel">
        <div class="border-b border-border p-5">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.broadcasts.detailBasicInfo') }}</h2>
        </div>
        <dl class="grid grid-cols-1 gap-4 p-5 sm:grid-cols-2">
          <div>
            <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">ID</dt>
            <dd class="mt-1 font-mono text-sm text-foreground">{{ broadcast.id }}</dd>
          </div>
          <div>
            <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.fieldTitle') }}</dt>
            <dd class="mt-1 text-sm text-foreground">{{ broadcast.title }}</dd>
          </div>
          <div>
            <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableRecipientType') }}</dt>
            <dd class="mt-1 font-mono text-sm text-foreground">{{ formatRecipientType(broadcast.recipient_type) }}</dd>
          </div>
          <div>
            <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableCreatedAt') }}</dt>
            <dd class="mt-1 font-mono text-sm text-foreground">{{ formatDate(broadcast.created_at) || '-' }}</dd>
          </div>
        </dl>
      </div>

      <!-- Execution Status -->
      <div class="mx-panel">
        <div class="border-b border-border p-5">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.broadcasts.detailExecution') }}</h2>
        </div>
        <div class="p-5">
          <dl class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableStatus') }}</dt>
              <dd class="mt-1">
                <Badge variant="outline" :class="statusBadgeClass(broadcast.status)">{{ formatStatus(broadcast.status) }}</Badge>
              </dd>
            </div>
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableRecipientCount') }}</dt>
              <dd class="mx-stat-value mt-1 text-2xl font-semibold text-foreground">{{ broadcast.recipient_count }}</dd>
            </div>
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableSuccessCount') }}</dt>
              <dd class="mx-stat-value mt-1 text-2xl font-semibold" :class="broadcast.success_count > 0 ? 'text-success' : 'text-foreground'">{{ broadcast.success_count }}</dd>
            </div>
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.tableFailedCount') }}</dt>
              <dd class="mx-stat-value mt-1 text-2xl font-semibold" :class="broadcast.failed_count > 0 ? 'text-destructive' : 'text-foreground'">{{ broadcast.failed_count }}</dd>
            </div>
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.fieldStartedAt') }}</dt>
              <dd class="mt-1 font-mono text-sm text-foreground">{{ formatDate(broadcast.started_at || '') || '-' }}</dd>
            </div>
            <div>
              <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.fieldCompletedAt') }}</dt>
              <dd class="mt-1 font-mono text-sm text-foreground">{{ formatDate(broadcast.completed_at || '') || '-' }}</dd>
            </div>
          </dl>
          <div v-if="broadcast.last_error" class="mt-4">
            <dt class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.broadcasts.fieldLastError') }}</dt>
            <dd class="mt-1 rounded-sm border border-destructive/30 bg-destructive/10 p-3 font-mono text-sm text-destructive">{{ broadcast.last_error }}</dd>
          </div>
        </div>
      </div>

      <!-- Message Content -->
      <div class="mx-panel">
        <div class="border-b border-border p-5">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.broadcasts.detailMessageContent') }}</h2>
        </div>
        <div class="p-5">
          <div class="rounded-sm border border-border bg-muted/10 p-4">
            <div class="prose prose-sm max-w-none break-words whitespace-pre-wrap dark:prose-invert" v-html="broadcast.message_html" />
          </div>
        </div>
      </div>

      <!-- Attachment -->
      <div v-if="broadcast.attachment_url" class="mx-panel">
        <div class="border-b border-border p-5">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.broadcasts.detailAttachment') }}</h2>
        </div>
        <div class="p-5">
          <div class="flex items-center gap-3">
            <Paperclip class="h-4 w-4 text-muted-foreground" />
            <a :href="broadcast.attachment_url" target="_blank" rel="noopener noreferrer" class="break-all font-mono text-sm text-primary underline underline-offset-4 hover:text-primary/80">
              {{ broadcast.attachment_name || broadcast.attachment_url }}
            </a>
          </div>
        </div>
      </div>
    </template>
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
