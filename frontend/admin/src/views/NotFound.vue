<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { Compass } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

const { locale } = useI18n()
const router = useRouter()

// 与 Forbidden.vue 同构：错误页文案不依赖后台接口，直接按当前语言取值。
const content = computed(() => {
  if (locale.value === 'zh-TW') {
    return {
      title: '頁面不存在',
      desc: '您訪問的地址不存在或已被移除，請檢查網址後再試。',
      backHome: '返回首頁',
      goBack: '返回上一頁',
    }
  }
  if (locale.value === 'en-US') {
    return {
      title: 'Page Not Found',
      desc: 'The page you are looking for does not exist or has been removed. Please check the URL.',
      backHome: 'Back to Home',
      goBack: 'Go Back',
    }
  }
  return {
    title: '页面不存在',
    desc: '您访问的地址不存在或已被移除，请检查网址后再试。',
    backHome: '返回首页',
    goBack: '返回上一页',
  }
})

const handleBack = () => {
  window.history.length > 1 ? router.back() : router.push('/')
}
</script>

<template>
  <div class="mx-auto max-w-2xl mx-panel p-6 text-center sm:p-10">
    <div class="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-md border border-border bg-muted/40 text-muted-foreground">
      <Compass class="h-7 w-7" />
    </div>
    <h1 class="text-2xl font-bold tracking-tight">{{ content.title }}</h1>
    <p class="mt-3 text-sm text-muted-foreground">{{ content.desc }}</p>
    <div class="mt-8 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-center">
      <Button class="mx-action-ghost w-full sm:w-auto" variant="outline" @click="handleBack">{{ content.goBack }}</Button>
      <Button class="mx-action w-full sm:w-auto" @click="router.push('/')">{{ content.backHome }}</Button>
    </div>
  </div>
</template>
