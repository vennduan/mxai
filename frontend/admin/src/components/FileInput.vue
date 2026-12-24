<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

interface Props {
  accept?: string
  multiple?: boolean
  disabled?: boolean
  buttonText?: string
  class?: string
}

const props = withDefaults(defineProps<Props>(), {
  accept: '*',
  multiple: false,
  disabled: false,
})

const { t } = useI18n()

// 按钮文案默认走 i18n：调用方仍可显式传 buttonText 覆盖；
// 默认值放在渲染期求值，避免 withDefaults 里把语言写死成构建期常量。
const buttonLabel = computed(() => props.buttonText ?? t('admin.fileInput.selectFile'))

const emit = defineEmits<{
  (e: 'change', files: FileList | null): void
}>()

const inputRef = ref<HTMLInputElement | null>(null)
const fileName = ref<string>('')

function trigger() {
  inputRef.value?.click()
}

function onChange(e: Event) {
  const target = e.target as HTMLInputElement
  const files = target.files
  fileName.value = files && files.length > 0
    ? (files.length === 1 ? (files[0]?.name ?? '') : t('admin.fileInput.selectedFiles', { count: files.length }))
    : ''
  emit('change', files)
}
</script>

<template>
  <div :class="cn('flex items-center gap-2', props.class)">
    <input
      ref="inputRef"
      type="file"
      :accept="accept"
      :multiple="multiple"
      :disabled="disabled"
      class="hidden"
      @change="onChange"
    />
    <Button type="button" variant="outline" :disabled="disabled" @click="trigger">
      {{ buttonLabel }}
    </Button>
    <span v-if="fileName" class="text-sm text-muted-foreground">{{ fileName }}</span>
  </div>
</template>
