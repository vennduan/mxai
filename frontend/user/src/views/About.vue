<template>
  <div class="about-page min-h-screen bg-background text-foreground pt-20 pb-16">
    <div class="container mx-auto px-4 max-w-4xl">
      <!-- 标题区：小标签 + 大标题 + 渐隐分隔线 -->
      <header class="mb-10 mt-12">
        <p class="mx-label">{{ t('nav.about') }}</p>
        <h1 class="mt-3 text-4xl md:text-6xl font-black tracking-tight text-foreground">
          {{ heroTitle || t('nav.about') }}
        </h1>
        <p v-if="heroSubtitle" class="mt-4 max-w-2xl text-base md:text-lg text-muted-foreground leading-relaxed">
          {{ heroSubtitle }}
        </p>
        <hr class="mx-divider mt-8" />
      </header>

      <div class="mx-panel p-7 md:p-11">
        <div v-if="hasIntroduction" class="mb-10">
          <p class="text-[15px] md:text-base text-muted-foreground leading-[1.7] whitespace-pre-line">
            {{ introductionText }}
          </p>
        </div>

        <div v-if="hasServices" class="mb-10">
          <h2 v-if="servicesTitle" class="mb-5 flex items-center gap-3 text-xl md:text-2xl font-bold text-foreground">
            <span class="h-5 w-0.5 bg-primary"></span>
            {{ servicesTitle }}
          </h2>
          <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div
              v-for="(service, index) in serviceItems"
              :key="`about-service-${index}`"
              class="flex items-start gap-3 rounded-md border border-border bg-card px-4 py-3 transition-colors hover:border-primary/50"
            >
              <Check class="h-5 w-5 flex-none text-primary mt-0.5" />
              <span class="text-sm text-muted-foreground leading-relaxed">{{ service }}</span>
            </div>
          </div>
        </div>

        <div v-if="hasContact">
          <hr v-if="hasIntroduction || hasServices" class="mx-divider mb-9" />
          <h2 v-if="contactTitle" class="mb-5 flex items-center gap-3 text-xl md:text-2xl font-bold text-foreground">
            <span class="h-5 w-0.5 bg-primary"></span>
            {{ contactTitle }}
          </h2>
          <p v-if="contactText" class="mb-7 whitespace-pre-line text-[15px] text-muted-foreground leading-[1.7]">
            {{ contactText }}
          </p>
          <div v-if="hasContactLinks" class="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <a v-if="contactConfig?.telegram" :href="contactConfig.telegram" target="_blank" rel="noopener noreferrer"
              class="group flex items-center justify-center gap-3 rounded-md border border-border bg-card px-5 py-3.5 text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground">
              <svg class="h-5 w-5 text-primary" fill="currentColor" viewBox="0 0 24 24">
                <path
                  d="M12 0C5.373 0 0 5.373 0 12s5.373 12 12 12 12-5.373 12-12S18.627 0 12 0zm5.894 8.221l-1.97 9.28c-.145.658-.537.818-1.084.508l-3-2.21-1.446 1.394c-.14.18-.357.295-.6.295-.002 0-.003 0-.005 0l.213-3.054 5.56-5.022c.24-.213-.054-.334-.373-.121l-6.869 4.326-2.96-.924c-.64-.203-.658-.64.135-.954l11.566-4.458c.538-.196 1.006.128.832.941z" />
              </svg>
              <span class="font-mono text-sm uppercase tracking-wider">Telegram</span>
            </a>
            <a v-if="contactConfig?.whatsapp" :href="contactConfig.whatsapp" target="_blank" rel="noopener noreferrer"
              class="group flex items-center justify-center gap-3 rounded-md border border-border bg-card px-5 py-3.5 text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground">
              <svg class="h-5 w-5 text-primary" fill="currentColor" viewBox="0 0 24 24">
                <path
                  d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413Z" />
              </svg>
              <span class="font-mono text-sm uppercase tracking-wider">WhatsApp</span>
            </a>
            <a v-if="contactConfig?.email" :href="`mailto:${contactConfig.email}`"
              class="group flex items-center justify-center gap-3 rounded-md border border-border bg-card px-5 py-3.5 text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground">
              <Mail class="h-5 w-5 text-primary" />
              <span class="font-mono text-sm uppercase tracking-wider">{{ t('footer.email') }}</span>
            </a>
            <a v-if="contactConfig?.support_url" :href="contactConfig.support_url"
              :target="contactConfig.support_url.startsWith('https://') ? '_blank' : undefined" rel="noopener noreferrer"
              class="group flex items-center justify-center gap-3 rounded-md border border-border bg-card px-5 py-3.5 text-muted-foreground transition-colors hover:border-primary/50 hover:text-foreground">
              <Headphones class="h-5 w-5 text-primary" />
              <span class="font-mono text-sm uppercase tracking-wider">{{ t('footer.supportUrl') }}</span>
            </a>
          </div>
        </div>

        <!-- 未配置站内容时的空态：与 /privacy、/terms 用同一套「暂无内容」呈现 -->
        <div v-if="!hasContent" class="py-20 flex flex-col items-center text-center">
          <FileText class="w-10 h-10 mb-4 text-muted-foreground" :stroke-width="1.5" />
          <p class="text-base font-medium text-muted-foreground">{{ t('common.noContent') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Check, Mail, Headphones, FileText } from 'lucide-vue-next'
import { useAbout } from '../composables/useAbout'

const { t } = useI18n()

const {
  contactConfig, heroTitle, heroSubtitle, introductionText, servicesTitle, contactTitle, contactText,
  serviceItems, hasIntroduction, hasServices, hasContactLinks, hasContact, hasContent,
} = useAbout()
</script>
