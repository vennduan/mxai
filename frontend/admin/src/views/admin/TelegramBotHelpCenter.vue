<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTelegramBotSettings } from '@/composables/useTelegramBotSettings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { ArrowDown, ArrowUp, Loader2, Plus, Save, Trash2 } from 'lucide-vue-next'

const { t } = useI18n()
const {
  addHelpItem,
  currentLang,
  fetchConfig,
  form,
  languages,
  loading,
  moveHelpItem,
  removeHelpItem,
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
        <div class="mx-label">{{ t('admin.navItems.telegramBotHelpCenter') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.settings.helpTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.helpDesc') }}</p>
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
      <div class="flex flex-col gap-3 border-b border-border p-5 sm:flex-row sm:items-center sm:justify-between">
        <div class="space-y-1">
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.settings.helpTitle') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.helpDesc') }}</p>
        </div>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <span class="mx-label-dim w-fit rounded-sm border border-border bg-muted/40 px-2 py-1">{{ currentLang }}</span>
          <Button type="button" size="sm" variant="outline" class="w-full rounded-none sm:w-auto" @click="addHelpItem">
            <Plus class="mr-1 h-4 w-4" />
            {{ t('telegramBot.settings.helpAdd') }}
          </Button>
        </div>
      </div>
      <div class="space-y-4 p-5">
        <div class="flex flex-col gap-3 rounded-sm border border-border bg-muted/10 px-4 py-3 sm:flex-row sm:items-center">
          <span class="mx-dot" :class="form.help.enabled ? '' : 'bg-muted-foreground shadow-none'" />
          <Switch id="help-enabled" v-model="form.help.enabled" />
          <Label for="help-enabled" class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.settings.helpEnabled') }}</Label>
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpCenterTitle') }}</Label>
          <Input v-model="form.help.title[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpCenterTitlePlaceholder')" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpIntro') }}</Label>
          <Textarea v-model="form.help.intro[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpIntroPlaceholder')" rows="2" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpCenterHint') }}</Label>
          <Textarea v-model="form.help.center_hint[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpCenterHintPlaceholder')" rows="2" />
        </div>
        <div class="space-y-2">
          <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpSupportHint') }}</Label>
          <Textarea v-model="form.help.support_hint[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpSupportHintPlaceholder')" rows="2" />
        </div>
        <div v-if="form.help.items.length === 0" class="rounded-sm border border-dashed border-border p-6 text-center">
          <span class="mx-label-dim">{{ t('telegramBot.settings.helpEmpty') }}</span>
        </div>
        <div
          v-for="(item, index) in form.help.items"
          :key="`help-${index}`"
          class="space-y-3 rounded-sm border border-border bg-muted/10 p-4"
        >
          <div class="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
            <Switch :id="`help-enabled-${index}`" v-model="item.enabled" />
            <Input
              v-model="item.key"
              :placeholder="t('telegramBot.settings.helpKeyPlaceholder')"
              class="w-full min-w-[120px] flex-1 rounded-none font-mono"
            />
            <Button
              type="button"
              size="icon"
              variant="ghost"
              class="rounded-none"
              :disabled="index === 0"
              @click="moveHelpItem(index, 'up')"
            >
              <ArrowUp class="h-4 w-4" />
            </Button>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              class="rounded-none"
              :disabled="index === form.help.items.length - 1"
              @click="moveHelpItem(index, 'down')"
            >
              <ArrowDown class="h-4 w-4" />
            </Button>
            <Button type="button" size="icon" variant="ghost" class="rounded-none" @click="removeHelpItem(index)">
              <Trash2 class="h-4 w-4 text-destructive" />
            </Button>
          </div>
          <div class="space-y-1">
            <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpSummary') }}</Label>
            <Input v-model="item.summary[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpSummaryPlaceholder')" />
          </div>
          <div class="space-y-1">
            <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpItemTitle') }}</Label>
            <Input v-model="item.title[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpItemTitlePlaceholder')" />
          </div>
          <div class="space-y-1">
            <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpContent') }}</Label>
            <Textarea v-model="item.content[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.helpContentPlaceholder')" rows="4" />
          </div>
          <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
            <div class="space-y-1">
              <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.helpOrder') }}</Label>
              <Input v-model.number="item.order" type="number" class="rounded-none font-mono tabular-nums" />
            </div>
            <div class="flex items-center gap-2 pt-6">
              <Switch :id="`help-support-link-${index}`" v-model="item.show_support_link" />
              <Label :for="`help-support-link-${index}`" class="font-mono text-xs uppercase tracking-wider text-muted-foreground">{{ t('telegramBot.settings.helpShowSupportLink') }}</Label>
            </div>
          </div>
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
