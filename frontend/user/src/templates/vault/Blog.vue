<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-10 pt-2">
    <header class="mt-6 flex flex-col items-start gap-2">
      <p class="mx-label">{{ t('nav.blog') }}</p>
      <h1 class="text-[34px] font-extrabold">{{ t('nav.blog') }}</h1>
      <p class="text-muted-foreground">{{ t('blog.subtitle') }}</p>
      <hr class="mx-divider mt-4 w-full" />
    </header>

    <div class="relative my-7 max-w-[520px]">
      <Search class="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
      <Input v-model="searchKeyword" type="text" class="h-11 pl-10 pr-[88px]" :placeholder="t('blog.searchPlaceholder')" />
      <Button v-if="searchKeyword" type="button" variant="ghost" size="sm" class="absolute right-1.5 top-1/2 h-8 -translate-y-1/2" @click="searchKeyword = ''">{{ t('blog.searchClear') }}</Button>
    </div>

    <!-- Loading -->
    <div v-if="loading" class="grid gap-5 grid-cols-[repeat(auto-fill,minmax(280px,1fr))]">
      <div v-for="i in 6" :key="i" class="h-[280px] rounded-md border bg-card opacity-50"></div>
    </div>

    <!-- Posts -->
    <template v-else-if="posts.length > 0">
      <div class="grid gap-5 grid-cols-[repeat(auto-fill,minmax(280px,1fr))]">
        <RouterLink
          v-for="post in posts"
          :key="post.id"
          class="group mx-panel mx-panel-hover flex flex-col p-[22px]"
          :to="`/blog/${post.slug}`"
        >
          <div v-if="post.thumbnail" class="-mx-[22px] -mt-[22px] mb-4 h-[168px] overflow-hidden">
            <img :src="getImageUrl(post.thumbnail)" :alt="getLocalizedText(post.title)" loading="lazy" class="h-full w-full object-cover" />
          </div>
          <div class="mb-1 flex items-center gap-2.5">
            <Badge :variant="post.type === 'blog' ? 'accent' : 'info'">{{ post.type === 'blog' ? t('nav.blog') : t('nav.notice') }}</Badge>
            <span class="font-mono text-[11px] text-muted-foreground tabular-nums">{{ formatDate(post.published_at) }}</span>
          </div>
          <h3 class="text-lg font-bold">{{ getLocalizedText(post.title) }}</h3>
          <p class="mt-1.5 flex-1 text-sm leading-relaxed text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
          <span class="mt-3 inline-flex items-center gap-1.5 font-mono text-[11px] uppercase tracking-[0.14em] text-primary">
            {{ t('blog.readMore') }} <ArrowRight class="h-3.5 w-3.5 transition group-hover:translate-x-0.5" />
          </span>
        </RouterLink>
      </div>

      <div v-if="totalPages > 1" class="mt-8 flex items-center justify-center gap-3.5">
        <Button variant="outline" size="icon" :disabled="currentPage <= 1" @click="changePage(currentPage - 1)"><ChevronLeft /></Button>
        <span class="font-mono text-sm tabular-nums">{{ currentPage }} / {{ totalPages }}</span>
        <Button variant="outline" size="icon" :disabled="currentPage >= totalPages" @click="changePage(currentPage + 1)"><ChevronRight /></Button>
      </div>
    </template>

    <!-- Empty -->
    <div v-else class="flex flex-col items-center gap-3 rounded-md border border-dashed py-16 text-center text-muted-foreground">
      <BookOpen class="h-10 w-10 opacity-60" />
      <p>{{ searchKeyword.trim() ? t('blog.noResults') : t('blog.empty') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowRight, BookOpen, ChevronLeft, ChevronRight, Search } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getImageUrl } from '../../utils/image'
import { usePostList } from '../../composables/usePostList'

const { t } = useI18n()

const {
  loading, posts, currentPage, totalPages, searchKeyword,
  getLocalizedText, formatDate, changePage,
} = usePostList('blog', { title: () => t('nav.blog'), canonicalPath: '/blog' })
</script>
