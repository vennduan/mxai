<template>
  <div class="min-h-screen bg-background text-foreground flex flex-col">

    <!-- Navbar is global -->

    <div class="flex-1 container mx-auto px-4 py-16 max-w-4xl relative z-10 mt-8">
      <div v-if="loading" class="flex justify-center py-20">
        <Loader2 class="w-8 h-8 animate-spin text-primary" />
      </div>

      <div v-else class="mx-panel mx-corner p-7 md:p-11">
        <header class="mb-9">
          <p class="mx-label">{{ eyebrow }}</p>
          <h1 class="mt-3 text-3xl md:text-4xl font-black text-foreground tracking-tight">
            {{ title }}
          </h1>
          <hr class="mx-divider mt-7" />
        </header>

        <div
          class="prose prose-gray dark:prose-invert prose-lg max-w-none prose-headings:font-bold prose-headings:tracking-tight prose-a:no-underline transition-colors theme-prose mx-legal-prose"
          v-html="content"></div>

        <div v-if="!content" class="py-20 flex flex-col items-center text-center">
          <FileText class="w-10 h-10 mb-4 text-muted-foreground" :stroke-width="1.5" />
          <p class="text-base font-medium text-muted-foreground">{{ t('common.noContent') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { FileText, Loader2 } from 'lucide-vue-next'
import { useLegal } from '../composables/useLegal'

const { t } = useI18n()

const props = defineProps<{
  type: 'terms' | 'privacy'
}>()

const { loading, title, eyebrow, content } = useLegal(() => props.type)
</script>

<style scoped>
/* 长文排版：等宽代码块 + 直角引用块 + 薄荷左边线 */
.mx-legal-prose :deep(blockquote) {
  border-left: 2px solid var(--ui-accent);
  border-radius: 0;
  background-color: var(--ui-bg-soft);
  padding: 0.9rem 1.1rem;
}

.mx-legal-prose :deep(pre) {
  font-family: var(--ui-font-mono);
  font-size: 0.85rem;
  line-height: 1.65;
  background-color: var(--ui-bg-soft);
  border: 1px solid var(--ui-border);
  border-radius: 0;
  padding: 1rem 1.1rem;
  overflow-x: auto;
}

.mx-legal-prose :deep(code) {
  font-family: var(--ui-font-mono);
  background-color: var(--ui-bg-soft);
  border: 1px solid var(--ui-border);
  border-radius: 0;
  padding: 0.1rem 0.35rem;
  font-size: 0.85em;
}

.mx-legal-prose :deep(pre code) {
  background: transparent;
  border: 0;
  padding: 0;
  font-size: inherit;
}

.mx-legal-prose :deep(p),
.mx-legal-prose :deep(li) {
  line-height: 1.7;
}
</style>
