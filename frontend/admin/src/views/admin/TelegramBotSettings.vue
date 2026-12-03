<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTelegramBotSettings } from '@/composables/useTelegramBotSettings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import MediaPicker from '@/components/admin/MediaPicker.vue'
import { Loader2, Save } from 'lucide-vue-next'

const { t } = useI18n()
const {
  currentLang,
  fetchConfig,
  form,
  languages,
  loading,
  saveConfig,
  saving,
} = useTelegramBotSettings()

onMounted(() => {
  fetchConfig()
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
      <div class="space-y-1.5">
        <div class="mx-label">{{ t('admin.navItems.telegramBotSettings') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.settings.title') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.subtitle') }}</p>
      </div>
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div class="flex max-w-full overflow-x-auto rounded-sm border border-border bg-card p-1">
          <button
            v-for="lang in languages"
            :key="lang.code"
            class="shrink-0 rounded-sm border px-3 py-1.5 font-mono text-xs uppercase tracking-wider transition-colors"
            :class="currentLang === lang.code ? 'border-primary/40 bg-primary/10 text-primary' : 'border-transparent text-muted-foreground hover:text-foreground'"
            @click="currentLang = lang.code"
          >
            {{ lang.name }}
          </button>
        </div>
        <Button class="w-full rounded-none sm:w-auto" :disabled="saving || loading" @click="saveConfig">
          <Loader2 v-if="saving" class="mr-2 h-4 w-4 animate-spin" />
          <Save v-else class="mr-2 h-4 w-4" />
          {{ t('telegramBot.settings.save') }}
        </Button>
      </div>
    </div>

    <div class="mx-panel">
      <div class="space-y-1 border-b border-border p-5">
        <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.settings.globalTitle') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.globalDesc') }}</p>
      </div>
      <div class="p-5">
        <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div class="flex flex-col gap-3 rounded-sm border border-border bg-muted/10 px-4 py-3 sm:flex-row sm:items-center">
            <span class="mx-dot" :class="form.enabled ? '' : 'bg-muted-foreground shadow-none'" />
            <Switch id="bot-enabled" v-model="form.enabled" />
            <Label for="bot-enabled" class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.settings.enabled') }}</Label>
          </div>
          <div class="space-y-2">
            <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.defaultLocale') }}</Label>
            <Select v-model="form.default_locale">
              <SelectTrigger class="rounded-none">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="zh-CN">简体中文</SelectItem>
                <SelectItem value="zh-TW">繁體中文</SelectItem>
                <SelectItem value="en-US">English</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
      </div>
    </div>

    <div class="mx-panel">
      <div class="flex flex-col gap-3 border-b border-border p-5 sm:flex-row sm:items-center sm:justify-between">
        <div class="space-y-1">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.settings.basicInfo') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.basicInfoDesc') }}</p>
        </div>
        <span class="mx-label-dim rounded-sm border border-border bg-muted/40 px-2 py-1">{{ currentLang }}</span>
      </div>
      <div class="space-y-4 p-5">
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.displayName') }}</Label>
          <Input v-model="form.basic.display_name" class="rounded-none" :placeholder="t('telegramBot.settings.displayNamePlaceholder')" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.description') }}</Label>
          <Textarea v-model="form.basic.description[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.descriptionPlaceholder')" rows="2" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.supportUrl') }}</Label>
          <Input v-model="form.basic.support_url" class="rounded-none" :placeholder="t('telegramBot.settings.supportUrlPlaceholder')" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.coverUrl') }}</Label>
          <MediaPicker v-model="form.basic.cover_url" scene="telegram" />
        </div>
      </div>
    </div>

    <div class="mx-panel">
      <div class="flex flex-col gap-3 border-b border-border p-5 sm:flex-row sm:items-center sm:justify-between">
        <div class="space-y-1">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.settings.welcomeTitle') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.welcomeDesc') }}</p>
        </div>
        <span class="mx-label-dim rounded-sm border border-border bg-muted/40 px-2 py-1">{{ currentLang }}</span>
      </div>
      <div class="space-y-4 p-5">
        <div class="flex flex-col gap-3 rounded-sm border border-border bg-muted/10 px-4 py-3 sm:flex-row sm:items-center">
          <span class="mx-dot" :class="form.welcome.enabled ? '' : 'bg-muted-foreground shadow-none'" />
          <Switch id="welcome-enabled" v-model="form.welcome.enabled" />
          <Label for="welcome-enabled" class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.settings.welcomeEnabled') }}</Label>
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.welcomeMessage') }}</Label>
          <Textarea v-model="form.welcome.message[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.welcomeMessagePlaceholder')" rows="3" />
        </div>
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
