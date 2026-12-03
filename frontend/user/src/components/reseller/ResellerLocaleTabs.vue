<template>
  <div class="inline-flex border border-border bg-muted/40 p-0.5">
    <button
      v-for="loc in locales"
      :key="loc"
      type="button"
      class="border px-3 py-1 font-mono text-[11px] font-medium uppercase tracking-[0.12em] transition-colors"
      :class="
        loc === modelValue
          ? 'border-primary/50 bg-primary/10 text-primary'
          : 'border-transparent text-muted-foreground hover:border-border hover:text-foreground'
      "
      @click="emit('update:modelValue', loc)"
    >
      {{ labels?.[loc] ?? loc }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { resellerLocales, type ResellerLocale } from '../../utils/resellerSiteConfig'

defineProps<{ modelValue: ResellerLocale; labels?: Record<string, string> }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: ResellerLocale): void }>()

const locales = resellerLocales
</script>
