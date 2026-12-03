<template>
  <div class="flex min-h-[60vh] items-center justify-center px-4 py-12">
    <div class="mx-corner relative w-full max-w-[680px] rounded-md border border-border bg-card p-10 sm:p-12">
      <div class="mx-scanlines pointer-events-none absolute inset-0" aria-hidden="true"></div>
      <div class="relative z-10 text-center">
        <p class="mx-label">{{ brandSiteName }}</p>
        <p class="mx-glow mt-5 font-mono text-[84px] font-black leading-none text-primary">
          404
        </p>
        <p class="mx-label-dim mt-4">{{ t('notFoundPage.title') }}</p>
        <p class="mx-auto mt-3 max-w-prose leading-relaxed text-muted-foreground">{{ t('notFoundPage.description', { site: brandSiteName }) }}</p>

        <hr class="mx-divider mt-7" />

        <div class="mt-7 rounded-md border border-border bg-secondary p-5 text-left">
          <p class="mb-3 mx-label-dim">{{ t('notFoundPage.quickLinksTitle') }}</p>
          <div class="flex flex-wrap gap-2">
            <Button as-child variant="outline" size="sm">
              <RouterLink to="/products"><ShoppingBag /> {{ t('nav.products') }}</RouterLink>
            </Button>
            <Button as-child variant="outline" size="sm">
              <RouterLink to="/notice"><Bell /> {{ t('nav.notice') }}</RouterLink>
            </Button>
            <Button as-child variant="outline" size="sm">
              <RouterLink to="/blog"><BookOpen /> {{ t('nav.blog') }}</RouterLink>
            </Button>
          </div>
        </div>

        <div class="mt-7 flex flex-wrap justify-center gap-3.5">
          <Button as-child class="h-11 px-6 max-[640px]:w-full">
            <RouterLink to="/"><Home /> {{ t('notFoundPage.backHome') }}</RouterLink>
          </Button>
          <Button variant="outline" class="h-11 px-6 max-[640px]:w-full" @click="goBack">
            <ArrowLeft /> {{ t('notFoundPage.backPrevious') }}
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Bell, BookOpen, Home, ShoppingBag } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useNotFound } from '../../composables/useNotFound'

const { t } = useI18n()

const { brandSiteName, goBack } = useNotFound()
</script>
