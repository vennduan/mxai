<template>
  <div
    class="blog-page min-h-screen bg-background text-foreground pt-20 pb-16 relative overflow-hidden">
    <div class="container mx-auto px-4 relative z-10">
      <!-- Page Header -->
      <header class="mb-12 mt-12">
        <p class="mx-label">{{ t('nav.blog') }}</p>
        <h1 class="mt-3 text-4xl md:text-6xl font-black tracking-tight text-foreground">{{ t('nav.blog') }}</h1>
        <p class="mt-4 max-w-2xl text-base md:text-lg text-muted-foreground leading-relaxed">
          {{ t('blog.subtitle') }}
        </p>
        <hr class="mx-divider mt-8" />
      </header>

      <!-- Search Box -->
      <div class="mb-10 max-w-xl">
        <div
          class="relative flex items-center rounded-md border border-border bg-card px-4 py-2.5 transition-colors focus-within:border-primary/60">
          <Search class="w-4 h-4 text-muted-foreground shrink-0" />
          <input v-model="searchKeyword" type="text" :placeholder="t('blog.searchPlaceholder')"
            class="flex-1 bg-transparent border-none outline-none px-3 text-sm text-foreground placeholder:text-muted-foreground" />
          <Button v-if="searchKeyword" type="button" variant="ghost" size="sm" @click="searchKeyword = ''">
            {{ t('blog.searchClear') }}
          </Button>
        </div>
      </div>

      <!-- Loading State -->
      <div v-if="loading" class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        <div v-for="i in 6" :key="i"
          class="h-[300px] animate-pulse border border-border bg-card">
        </div>
      </div>

      <!-- Posts Grid -->
      <div v-else-if="posts.length > 0">
        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <article v-for="post in posts" :key="post.id"
            class="group mx-panel mx-panel-hover flex cursor-pointer flex-col overflow-hidden transition-all"
            @click="goToPost(post.slug)">
            <!-- Thumbnail -->
            <div v-if="post.thumbnail" class="relative h-48 overflow-hidden border-b border-border">
              <img :src="getImageUrl(post.thumbnail)" :alt="getLocalizedText(post.title)"
                loading="lazy" class="w-full h-full object-cover transition-transform duration-500 group-hover:scale-105">
              <div class="absolute inset-0 bg-black/40"></div>
            </div>

            <div class="p-6 flex flex-col flex-1">
              <div class="flex items-center justify-between mb-5">
                <Badge :variant="post.type === 'blog' ? 'accent' : 'info'">
                  {{ post.type === 'blog' ? t('nav.blog') : t('nav.notice') }}
                </Badge>
                <time class="text-[11px] text-muted-foreground font-mono tabular-nums">
                  {{ formatDate(post.published_at) }}
                </time>
              </div>

              <h2
                class="text-lg md:text-xl font-bold mb-3 text-foreground transition-colors line-clamp-2 leading-snug">
                {{ getLocalizedText(post.title) }}
              </h2>

              <p class="text-sm text-muted-foreground mb-6 line-clamp-3 leading-relaxed flex-1">
                {{ getLocalizedText(post.summary) }}
              </p>

              <div
                class="flex items-center font-mono text-[11px] uppercase tracking-[0.14em] text-muted-foreground transition-colors group-hover:text-primary mt-auto border-t border-border pt-4">
                {{ t('blog.readMore') }}
                <ArrowRight class="w-3.5 h-3.5 ml-2 transition-transform group-hover:translate-x-1" />
              </div>
            </div>
          </article>
        </div>

        <!-- Pagination -->
        <PaginationNav
          :current-page="currentPage"
          :total-pages="totalPages"
          @change-page="changePage"
        />
      </div>

      <!-- Empty State -->
      <EmptyState v-else variant="soft" size="lg" :title="searchKeyword.trim() ? t('blog.noResults') : t('blog.empty')">
        <template #icon>
          <BookOpen class="w-16 h-16 text-muted-foreground opacity-60" :stroke-width="1.5" />
        </template>
      </EmptyState>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowRight, BookOpen, Search } from 'lucide-vue-next'
import { getImageUrl } from '../utils/image'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import EmptyState from '../components/EmptyState.vue'
import PaginationNav from '../components/PaginationNav.vue'
import { usePostList } from '../composables/usePostList'

const { t } = useI18n()

const {
  loading, posts, currentPage, totalPages, searchKeyword,
  getLocalizedText, formatDate, goToPost, changePage,
} = usePostList('blog', { title: () => t('nav.blog'), canonicalPath: '/blog' })
</script>

<style scoped>
.line-clamp-2 {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
}

.line-clamp-3 {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  line-clamp: 3;
}
</style>
