<template>
  <div
    class="blog-detail-page min-h-screen bg-background text-foreground pt-24 pb-16 relative overflow-hidden">
    <div class="container mx-auto px-4 max-w-4xl relative z-10">
      <!-- Loading State -->
      <div v-if="loading" class="animate-pulse space-y-8">
        <div class="h-3 w-1/3 bg-muted"></div>
        <div class="space-y-4">
          <div class="h-12 w-3/4 bg-muted"></div>
          <div class="h-6 w-1/2 bg-muted"></div>
        </div>
        <div class="h-96 border border-border bg-card"></div>
      </div>

      <!-- Post Content -->
      <article v-else-if="post">
        <!-- Breadcrumb -->
        <nav class="mb-8 flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground">
          <router-link to="/" class="transition-colors hover:text-primary">{{ t('nav.home')
          }}</router-link>
          <span class="text-border">/</span>
          <router-link :to="backLink" class="transition-colors hover:text-primary">{{ backText
          }}</router-link>
          <span class="text-border">/</span>
          <span class="truncate max-w-[200px] text-foreground">{{ getLocalizedText(post.title) }}</span>
        </nav>

        <div class="mx-panel mx-corner p-7 md:p-11">
          <!-- Featured Image -->
          <div v-if="post.thumbnail" class="mb-10 relative h-64 md:h-96 overflow-hidden border border-border">
            <img :src="getImageUrl(post.thumbnail)" :alt="getLocalizedText(post.title)"
              loading="lazy" class="w-full h-full object-cover">
            <div class="absolute inset-0 bg-black/30 dark:bg-black/40"></div>
          </div>

          <!-- Post Header -->
          <header class="mb-10">
            <div class="flex flex-wrap items-center gap-3 mb-5">
              <Badge :variant="post.type === 'blog' ? 'accent' : 'info'">
                {{ post.type === 'blog' ? t('nav.blog') : t('nav.notice') }}
              </Badge>
              <time class="font-mono text-[11px] text-muted-foreground tabular-nums">
                {{ formatDate(post.published_at) }}
              </time>
            </div>

            <h1 class="text-3xl md:text-5xl font-black text-foreground mb-5 leading-[1.15] tracking-tight">
              {{ getLocalizedText(post.title) }}
            </h1>

            <p v-if="post.summary" class="text-base md:text-lg text-muted-foreground leading-[1.7]">
              {{ getLocalizedText(post.summary) }}
            </p>

            <hr class="mx-divider mt-8" />
          </header>

          <!-- Post Content -->
          <div v-html="processHtmlForDisplay(getLocalizedText(post.content))"
            class="prose prose-lg max-w-none dark:prose-invert theme-prose mx-prose">
          </div>

          <!-- Related Products -->
          <section v-if="relatedProducts.length" class="mt-14">
            <h2 class="mb-6 flex items-center gap-3 text-xl md:text-2xl font-bold text-foreground">
              <span class="h-5 w-0.5 bg-primary"></span>
              {{ t('blog.relatedProducts') }}
            </h2>
            <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
              <router-link
                v-for="rp in relatedProducts"
                :key="rp.id"
                :to="`/products/${rp.slug}`"
                class="group flex items-center gap-4 border border-border bg-card p-3 transition-colors hover:border-primary/50"
              >
                <div v-if="rp.image"
                  class="h-14 w-14 shrink-0 overflow-hidden border border-border bg-muted">
                  <img :src="getImageUrl(rp.image)" :alt="getLocalizedText(rp.title)" loading="lazy"
                    class="h-full w-full object-cover transition-transform group-hover:scale-105" />
                </div>
                <div class="min-w-0 flex-1">
                  <div class="font-semibold text-foreground truncate text-sm">{{ getLocalizedText(rp.title) }}</div>
                  <div class="mt-1 font-mono text-sm text-primary tabular-nums">
                    {{ formatPrice(rp.price_amount) }}
                  </div>
                </div>
              </router-link>
            </div>
          </section>

          <!-- Footer -->
          <footer class="mt-14 flex justify-center border-t border-border pt-10">
            <Button as-child variant="outline" class="h-11 px-6">
              <router-link :to="backLink" class="group">
                <ArrowLeft class="transition-transform group-hover:-translate-x-1" />
                <span>{{ backText }}</span>
              </router-link>
            </Button>
          </footer>
        </div>
      </article>

      <!-- Error State -->
      <div v-else
        class="mx-panel mx-corner px-6 py-20 text-center">
        <AlertCircle class="w-12 h-12 mx-auto text-muted-foreground mb-6" :stroke-width="1.5" />
        <p class="mx-label mb-3">{{ t('blogDetail.notFound') }}</p>
        <Button as-child class="h-11 px-8">
          <router-link to="/blog">{{ t('blogDetail.backToBlog') }}</router-link>
        </Button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, AlertCircle } from 'lucide-vue-next'
import { getImageUrl } from '../utils/image'
import { processHtmlForDisplay } from '../utils/content'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useBlogDetail } from '../composables/useBlogDetail'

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
