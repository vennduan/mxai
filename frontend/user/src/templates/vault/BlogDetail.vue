<template>
  <div class="mx-auto w-full max-w-[860px] px-6 pb-10 pt-2">
    <!-- Loading -->
    <div v-if="loading" class="grid gap-4 pt-6">
      <div class="h-3 w-2/5 border bg-card"></div>
      <div class="h-11 w-3/4 border bg-card"></div>
      <div class="h-80 border bg-card"></div>
    </div>

    <!-- Post -->
    <article v-else-if="post">
      <nav class="flex flex-wrap items-center gap-1.5 py-[18px] font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
        <RouterLink to="/" class="hover:text-primary">{{ t('nav.home') }}</RouterLink>
        <ChevronRight class="h-3.5 w-3.5 flex-none" />
        <RouterLink :to="backLink" class="hover:text-primary">{{ backText }}</RouterLink>
        <ChevronRight class="h-3.5 w-3.5 flex-none" />
        <span class="max-w-[240px] truncate text-foreground">{{ getLocalizedText(post.title) }}</span>
      </nav>

      <div class="rounded-md border border-border bg-card p-[30px]">
        <div v-if="post.thumbnail" class="mb-7 h-80 overflow-hidden rounded-md border border-border">
          <img :src="getImageUrl(post.thumbnail)" :alt="getLocalizedText(post.title)" loading="lazy" class="h-full w-full object-cover" />
        </div>

        <header class="mb-6">
          <div class="mb-3.5 flex items-center gap-3">
            <Badge :variant="post.type === 'blog' ? 'accent' : 'info'">{{ post.type === 'blog' ? t('nav.blog') : t('nav.notice') }}</Badge>
            <span class="font-mono text-[11px] text-muted-foreground tabular-nums">{{ formatDate(post.published_at) }}</span>
          </div>
          <h1 class="text-[34px] font-extrabold leading-tight">{{ getLocalizedText(post.title) }}</h1>
          <p v-if="post.summary" class="mt-3.5 text-[17px] leading-[1.7] text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
          <hr class="mx-divider mt-6" />
        </header>

        <div
          class="prose max-w-none dark:prose-invert prose-a:text-primary mx-prose"
          v-html="processHtmlForDisplay(getLocalizedText(post.content))"
        ></div>

        <!-- 相关商品 -->
        <section v-if="relatedProducts.length" class="mt-9">
          <h2 class="mb-[18px] flex items-center gap-3 text-[21px] font-bold">
            <span class="h-6 w-[5px] flex-none bg-primary"></span>{{ t('blog.relatedProducts') }}
          </h2>
          <div class="grid gap-3.5 grid-cols-[repeat(auto-fill,minmax(220px,1fr))]">
            <RouterLink
              v-for="rp in relatedProducts"
              :key="rp.id"
              :to="`/products/${rp.slug}`"
              class="flex items-center gap-3.5 rounded-md border bg-secondary p-3 transition hover:border-primary/50"
            >
              <div v-if="rp.image" class="h-14 w-14 flex-none overflow-hidden rounded-sm border border-border">
                <img :src="getImageUrl(rp.image)" :alt="getLocalizedText(rp.title)" loading="lazy" class="h-full w-full object-cover" />
              </div>
              <div class="min-w-0">
                <div class="truncate font-bold">{{ getLocalizedText(rp.title) }}</div>
                <div class="mt-1 font-mono text-[13px] text-primary tabular-nums">{{ formatPrice(rp.price_amount) }}</div>
              </div>
            </RouterLink>
          </div>
        </section>

        <footer class="mt-8 flex justify-center border-t border-border pt-6">
          <Button as-child variant="outline" size="sm">
            <RouterLink :to="backLink"><ArrowLeft /> {{ backText }}</RouterLink>
          </Button>
        </footer>
      </div>
    </article>

    <!-- Error -->
    <div v-else class="my-10 flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p class="mx-label">{{ t('blogDetail.notFound') }}</p>
      <Button as-child class="mt-2">
        <RouterLink to="/blog">{{ t('blogDetail.backToBlog') }}</RouterLink>
      </Button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, AlertCircle, ChevronRight } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { getImageUrl } from '../../utils/image'
import { processHtmlForDisplay } from '../../utils/content'
import { useBlogDetail } from '../../composables/useBlogDetail'

const { t } = useI18n()

const {
  loading, post, relatedProducts, getLocalizedText, formatDate, formatPrice, backLink, backText,
} = useBlogDetail()
</script>

<style scoped>
/* 长文排版：等宽代码块 + 直角引用块 + 薄荷左边线 */
.mx-prose :deep(blockquote) {
  border-left: 2px solid var(--ui-accent);
  border-radius: 0;
  background-color: var(--ui-bg-soft);
  padding: 0.9rem 1.1rem;
}

.mx-prose :deep(pre) {
  font-family: var(--ui-font-mono);
  font-size: 0.85rem;
  line-height: 1.65;
  background-color: var(--ui-bg-soft);
  border: 1px solid var(--ui-border);
  border-radius: 0;
  padding: 1rem 1.1rem;
  overflow-x: auto;
}

.mx-prose :deep(code) {
  font-family: var(--ui-font-mono);
  background-color: var(--ui-bg-soft);
  border: 1px solid var(--ui-border);
  border-radius: 0;
  padding: 0.1rem 0.35rem;
  font-size: 0.85em;
}

.mx-prose :deep(pre code) {
  background: transparent;
  border: 0;
  padding: 0;
  font-size: inherit;
}

.mx-prose :deep(p),
.mx-prose :deep(li) {
  line-height: 1.7;
}
</style>
