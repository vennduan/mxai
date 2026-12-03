<template>
  <Card class="group relative overflow-hidden border border-border transition-all hover:border-primary/50 hover:shadow-[0_0_26px_-16px_rgba(0,255,194,0.8)]">
    <div class="flex items-start justify-between gap-3 p-4 sm:p-5">
      <div class="min-w-0">
        <p class="truncate font-mono text-[10px] font-medium uppercase tracking-[0.18em] text-muted-foreground">{{ label }}</p>
        <div class="mt-2 truncate font-mono text-xl font-medium tabular-nums leading-tight text-foreground sm:text-2xl" :class="{ 'mx-glow': mono }">
          <slot name="value">{{ value }}</slot>
        </div>
        <p v-if="hint" class="mt-1 truncate font-mono text-[11px] text-muted-foreground">{{ hint }}</p>
      </div>
      <span
        v-if="icon"
        class="flex h-10 w-10 shrink-0 items-center justify-center rounded-sm border border-border transition-colors group-hover:border-primary/40"
        :class="toneClass"
      >
        <component :is="icon" class="h-5 w-5" />
      </span>
    </div>
  </Card>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'
import { Card } from '@/components/ui/card'

const props = withDefaults(
  defineProps<{
    label: string
    value?: string | number
    hint?: string
    icon?: Component
    tone?: 'accent' | 'success' | 'warning' | 'info' | 'neutral'
    mono?: boolean
  }>(),
  { tone: 'accent', mono: false },
)

const toneClass = computed(
  () =>
    ({
      success: 'bg-success/10 text-success',
      warning: 'bg-warning/10 text-warning',
      info: 'bg-info/10 text-info',
      neutral: 'bg-muted text-muted-foreground',
      accent: 'bg-primary/10 text-primary',
    })[props.tone],
)
</script>
