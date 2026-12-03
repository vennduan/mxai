<template>
  <div
    class="notice-page min-h-screen bg-background text-foreground pt-20 pb-16">
    <div class="container mx-auto px-4">
      <!-- Page Header -->
      <header class="mb-12 mt-12">
        <p class="mx-label">{{ t('nav.notice') }}</p>
        <h1 class="mt-3 text-4xl md:text-6xl font-black tracking-tight text-foreground">{{ t('nav.notice') }}</h1>
        <p class="mt-4 max-w-2xl text-base md:text-lg text-muted-foreground leading-relaxed">
          {{ t('notice.subtitle') }}
        </p>
        <hr class="mx-divider mt-8" />
      </header>

      <!-- Loading State -->
      <div v-if="loading" class="space-y-3 max-w-4xl mx-auto">
        <div v-for="i in 6" :key="i"
          class="h-32 animate-pulse border border-border bg-card">
        </div>
      </div>

      <!-- Notices List -->
      <div v-else-if="notices.length > 0" class="max-w-4xl mx-auto space-y-3">
        <article v-for="notice in notices" :key="notice.id"
          class="group mx-panel mx-panel-hover flex cursor-pointer items-center gap-5 p-5 md:p-6"
          @click="goToNotice(notice.slug)">
          <!-- Icon Column -->
          <div
            class="hidden sm:flex flex-shrink-0 w-14 h-14 overflow-hidden border border-border bg-muted items-center justify-center text-primary">
            <img v-if="notice.thumbnail" :src="getImageUrl(notice.thumbnail)" :alt="getLocalizedText(notice.title)"
              loading="lazy" class="w-full h-full object-cover">
            <Bell v-else class="w-6 h-6" />
          </div>

          <!-- Content -->
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-3 mb-2">
              <Badge variant="accent">
                {{ t('nav.notice') }}
              </Badge>
              <time class="text-[11px] text-muted-foreground font-mono tabular-nums">
                {{ formatDate(notice.published_at) }}
              </time>
            </div>

            <h2
              class="text-lg font-bold text-foreground transition-colors truncate mb-1">
              {{ getLocalizedText(notice.title) }}
            </h2>

            <p class="text-sm text-muted-foreground line-clamp-1">
              {{ getLocalizedText(notice.summary) }}
            </p>
          </div>

          <!-- Arrow -->
          <ChevronRight
            class="flex-shrink-0 w-5 h-5 text-muted-foreground group-hover:text-primary transition-all group-hover:translate-x-1" />
        </article>

        <!-- Pagination -->
        <PaginationNav
          :current-page="currentPage"
          :total-pages="totalPages"
          @change-page="changePage"
        />
      </div>

      <!-- Empty State -->
      <EmptyState v-else variant="soft" size="lg" class="max-w-4xl mx-auto" :title="t('notice.empty')">
        <template #icon>
          <Bell class="w-16 h-16 text-muted-foreground opacity-60" :stroke-width="1.5" />
        </template>
      </EmptyState>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Bell, ChevronRight } from 'lucide-vue-next'
import { getImageUrl } from '../utils/image'
import { Badge } from '@/components/ui/badge'
import EmptyState from '../components/EmptyState.vue'
import PaginationNav from '../components/PaginationNav.vue'
import { usePostList } from '../composables/usePostList'

const { t } = useI18n()

const {
  loading, posts: notices, currentPage, totalPages,
  getLocalizedText, formatDate, goToPost: goToNotice, changePage,
} = usePostList('notice', { title: () => t('nav.notice'), canonicalPath: '/notice' })
</script>

<style scoped>
.line-clamp-1 {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 1;
  line-clamp: 1;
}
</style>
