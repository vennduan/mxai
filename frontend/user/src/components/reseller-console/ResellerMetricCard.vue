<template>
  <div class="mx-panel mx-panel-hover relative overflow-hidden p-4 sm:p-5">
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <p class="mx-label-dim truncate">{{ label }}</p>
        <p class="mx-stat-value mt-2 text-xl font-black sm:text-2xl">{{ value }}</p>
        <p v-if="hint" class="mt-1 text-xs text-muted-foreground">{{ hint }}</p>
      </div>
      <span
        v-if="icon"
        class="flex h-9 w-9 shrink-0 items-center justify-center border border-border transition-colors"
        :class="toneClass"
      >
        <component :is="icon" class="h-4 w-4" />
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, type Component } from 'vue'

const props = withDefaults(
  defineProps<{
    label: string
    value: string | number
    hint?: string
    icon?: Component
    tone?: 'accent' | 'success' | 'warning' | 'info' | 'neutral'
  }>(),
  { tone: 'accent' },
)

const toneClass = computed(
  () =>
    ({
      success: 'bg-success/10 text-success border-success/30',
      warning: 'bg-warning/10 text-warning border-warning/30',
      info: 'bg-info/10 text-info border-info/30',
      neutral: 'bg-muted text-muted-foreground border-border',
      accent: 'bg-primary/10 text-primary border-primary/30',
    })[props.tone],
)
</script>
