<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { AlertTriangle } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'

const { t } = useI18n()
const router = useRouter()
</script>

<template>
  <div class="flex flex-col items-center justify-center min-h-[60vh] px-6 text-center">
    <div class="w-16 h-16 rounded-md border border-warning/40 bg-warning/10 text-warning flex items-center justify-center mb-4">
      <AlertTriangle class="w-8 h-8" />
    </div>
    <p class="mx-label">{{ t('admin.layout.workspace') }}</p>
    <h2 class="mt-1.5 text-xl font-bold tracking-tight">{{ t('compliance.required.title') }}</h2>
    <p class="text-muted-foreground max-w-xl mb-6 leading-relaxed">
      {{ t('compliance.required.message') }}
    </p>
    <Button variant="outline" class="mx-action-ghost" @click="router.push({ name: 'dashboard' })">
      {{ t('compliance.required.back') }}
    </Button>
  </div>
</template>
