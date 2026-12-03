<template>
  <div class="mx-auto w-full max-w-[860px] px-6 pb-10 pt-2">
    <div v-if="loading" class="flex justify-center py-20">
      <Loader2 class="h-10 w-10 animate-spin text-primary motion-reduce:animate-none" />
    </div>

    <div v-else class="mt-7 rounded-md border border-border bg-card p-7 sm:p-9">
      <header class="mb-6">
        <p class="mx-label">{{ eyebrow }}</p>
        <h1 class="mb-4 mt-2.5 text-3xl font-extrabold">{{ title }}</h1>
        <hr class="mx-divider" />
      </header>
      <div
        v-if="content"
        class="prose max-w-none dark:prose-invert prose-a:text-primary mx-legal-prose"
        v-html="content"
      ></div>
      <div v-else class="flex flex-col items-center gap-3 py-16 text-center text-muted-foreground">
        <FileText class="h-10 w-10 opacity-60" />
        <p>{{ t('common.noContent') }}</p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { FileText, Loader2 } from 'lucide-vue-next'
import { useLegal } from '../../composables/useLegal'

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
