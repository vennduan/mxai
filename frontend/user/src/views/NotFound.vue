<template>
  <div class="min-h-screen bg-background text-foreground pt-20 pb-16">
    <div class="container mx-auto px-4">
      <div class="mx-panel mx-corner relative max-w-3xl mx-auto mt-12 p-8 md:p-12">
        <div class="mx-scanlines pointer-events-none absolute inset-0" aria-hidden="true"></div>
        <div class="relative z-10 text-center">
          <p class="mx-label">{{ brandSiteName }}</p>

          <p class="mt-6 font-mono text-7xl md:text-8xl font-black leading-none tracking-tight text-primary mx-glow">
            404
          </p>
          <p class="mx-label-dim mt-4">{{ t('notFoundPage.title') }}</p>

          <p class="mt-6 text-base md:text-lg text-muted-foreground leading-relaxed">
            {{ t('notFoundPage.description', { site: brandSiteName }) }}
          </p>

          <hr class="mx-divider mt-9" />

          <div class="mt-8">
            <p class="mx-label-dim mb-3 text-left">
              {{ t('notFoundPage.quickLinksTitle') }}
            </p>
            <div class="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" as-child>
                <RouterLink to="/products">
                  <ShoppingBag class="opacity-70" />
                  {{ t('nav.products') }}
                </RouterLink>
              </Button>
              <Button variant="outline" size="sm" as-child>
                <RouterLink to="/notice">
                  <Bell class="opacity-70" />
                  {{ t('nav.notice') }}
                </RouterLink>
              </Button>
              <Button variant="outline" size="sm" as-child>
                <RouterLink to="/blog">
                  <BookOpen class="opacity-70" />
                  {{ t('nav.blog') }}
                </RouterLink>
              </Button>
            </div>
          </div>

          <div class="mt-10 flex flex-col sm:flex-row items-center justify-center gap-3">
            <Button as-child class="min-w-[180px] h-11">
              <RouterLink to="/">
                <Home />
                {{ t('notFoundPage.backHome') }}
              </RouterLink>
            </Button>
            <Button type="button" variant="outline" class="min-w-[180px] h-11" @click="goBack">
              <ArrowLeft />
              {{ t('notFoundPage.backPrevious') }}
            </Button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Bell, BookOpen, Home, ShoppingBag } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useNotFound } from '../composables/useNotFound'

const { t } = useI18n()

const { brandSiteName, goBack } = useNotFound()
</script>
