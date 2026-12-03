<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useTelegramBotSettings } from '@/composables/useTelegramBotSettings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { ArrowDown, ArrowUp, Loader2, Plus, Save, Trash2 } from 'lucide-vue-next'

const { t } = useI18n()
const {
  addMenuItem,
  currentLang,
  fetchConfig,
  form,
  getMenuActionValueHint,
  getMenuActionValuePlaceholder,
  languages,
  loading,
  menuActionTypes,
  moveMenuItem,
  removeMenuItem,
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
        <div class="mx-label">{{ t('admin.navItems.telegramBotMenuSettings') }}</div>
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('telegramBot.settings.menuTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.menuDesc') }}</p>
      </div>
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center">
        <div class="overflow-x-auto">
          <div class="flex w-max rounded-sm border border-border bg-card p-1">
            <button
              v-for="lang in languages"
              :key="lang.code"
              class="shrink-0 whitespace-nowrap rounded-sm border px-3 py-1.5 font-mono text-xs uppercase tracking-wider transition-colors"
              :class="currentLang === lang.code ? 'border-primary/40 bg-primary/10 text-primary' : 'border-transparent text-muted-foreground hover:text-foreground'"
              @click="currentLang = lang.code"
            >
              {{ lang.name }}
            </button>
          </div>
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
          <h2 class="text-base font-semibold tracking-tight">{{ t('telegramBot.settings.menuTitle') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('telegramBot.settings.menuDesc') }}</p>
        </div>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <span class="mx-label-dim w-fit rounded-sm border border-border bg-muted/40 px-2 py-1">{{ currentLang }}</span>
          <Button class="w-full rounded-none sm:w-auto" type="button" size="sm" variant="outline" @click="addMenuItem">
            <Plus class="mr-1 h-4 w-4" />
            {{ t('telegramBot.settings.menuAdd') }}
          </Button>
        </div>
      </div>
      <div class="space-y-3 p-5">
        <div v-if="form.menu.items.length === 0" class="rounded-sm border border-dashed border-border p-6 text-center">
          <span class="mx-label-dim">{{ t('telegramBot.settings.menuEmpty') }}</span>
        </div>
        <div
          v-for="(item, index) in form.menu.items"
          :key="index"
          class="space-y-3 rounded-sm border border-border bg-muted/10 p-4"
        >
          <div class="space-y-3">
            <div class="flex items-center gap-2">
              <span class="mx-dot" :class="item.enabled ? '' : 'bg-muted-foreground shadow-none'" />
              <Switch :id="`menu-enabled-${index}`" v-model="item.enabled" />
              <Input
                v-model="item.key"
                :placeholder="t('telegramBot.settings.menuKeyPlaceholder')"
                class="min-w-0 w-full flex-1 rounded-none font-mono"
              />
            </div>
            <div class="flex flex-wrap gap-2">
              <Button
                class="flex-1 rounded-none font-mono uppercase tracking-wider sm:flex-none"
                type="button"
                size="sm"
                variant="outline"
                :disabled="index === 0"
                @click="moveMenuItem(index, 'up')"
              >
                <ArrowUp class="mr-1 h-4 w-4" />
                {{ t('telegramBot.settings.menuMoveUp') }}
              </Button>
              <Button
                class="flex-1 rounded-none font-mono uppercase tracking-wider sm:flex-none"
                type="button"
                size="sm"
                variant="outline"
                :disabled="index === form.menu.items.length - 1"
                @click="moveMenuItem(index, 'down')"
              >
                <ArrowDown class="mr-1 h-4 w-4" />
                {{ t('telegramBot.settings.menuMoveDown') }}
              </Button>
              <Button class="w-full rounded-none font-mono uppercase tracking-wider text-destructive hover:text-destructive sm:w-auto" type="button" size="sm" variant="outline" @click="removeMenuItem(index)">
                <Trash2 class="mr-1 h-4 w-4" />
                {{ t('admin.common.delete') }}
              </Button>
            </div>
          </div>
          <div class="space-y-1">
            <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.menuLabel') }}</Label>
            <Input v-model="item.label[currentLang]" class="rounded-none" :placeholder="t('telegramBot.settings.menuLabelPlaceholder')" />
          </div>
          <div class="grid grid-cols-1 gap-3 md:grid-cols-3">
            <div class="space-y-1">
              <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.menuActionType') }}</Label>
              <Select v-model="item.action.type">
                <SelectTrigger class="rounded-none">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem v-for="actionType in menuActionTypes" :key="actionType" :value="actionType">
                    {{ t(`telegramBot.settings.menuActionType_${actionType}`) }}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div class="space-y-1">
              <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.menuActionValue') }}</Label>
              <Input v-model="item.action.value" class="rounded-none font-mono" :placeholder="getMenuActionValuePlaceholder(item.action.type)" />
              <p class="text-xs text-muted-foreground">
                {{ getMenuActionValueHint(item.action.type) }}
              </p>
            </div>
            <div class="space-y-1">
              <Label class="mx-label-dim text-[11px] mb-1.5 block">{{ t('telegramBot.settings.menuOrder') }}</Label>
              <Input v-model.number="item.order" type="number" class="rounded-none font-mono tabular-nums" />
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
