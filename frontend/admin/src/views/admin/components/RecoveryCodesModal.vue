<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { notifySuccess } from '@/utils/notify'

const props = defineProps<{ open: boolean; codes: string[] }>()
const emit = defineEmits<{ (e: 'update:open', value: boolean): void }>()

const { t } = useI18n()
const acknowledged = ref(false)

const close = () => {
  if (!acknowledged.value) return
  emit('update:open', false)
  acknowledged.value = false
}

const copyAll = async () => {
  await navigator.clipboard.writeText(props.codes.join('\n'))
  notifySuccess(t('admin.twofa.recovery.copied'))
}

const downloadTxt = () => {
  const blob = new Blob([props.codes.join('\n') + '\n'], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'dujiao-2fa-recovery-codes.txt'
  a.click()
  URL.revokeObjectURL(url)
}

watch(
  () => props.open,
  (val) => {
    if (val) acknowledged.value = false
  },
)
</script>

<template>
  <Dialog :open="open" @update:open="(v) => { if (acknowledged) emit('update:open', v) }">
    <DialogScrollContent
      class="mx-panel mx-corner w-[calc(100vw-1rem)] max-w-md bg-card p-4 shadow-none sm:p-6 sm:rounded-sm"
      @interact-outside="(e: Event) => e.preventDefault()"
    >
      <DialogHeader>
        <DialogTitle class="font-mono text-sm uppercase tracking-[0.16em] text-destructive">{{ t('admin.twofa.recovery.title') }}</DialogTitle>
      </DialogHeader>

      <p class="text-sm text-muted-foreground">{{ t('admin.twofa.recovery.warning') }}</p>

      <div class="mt-2 grid grid-cols-2 gap-2 rounded-sm border border-border bg-muted/40 p-3 font-mono text-sm">
        <div v-for="c in codes" :key="c" class="px-2 py-1">{{ c }}</div>
      </div>

      <div class="flex gap-2 mt-3">
        <Button variant="outline" class="flex-1 rounded-none" @click="copyAll">{{ t('admin.twofa.recovery.copyAll') }}</Button>
        <Button variant="outline" class="flex-1 rounded-none" @click="downloadTxt">{{ t('admin.twofa.recovery.download') }}</Button>
      </div>

      <label class="mt-4 flex cursor-pointer items-center gap-2 text-sm">
        <Checkbox :model-value="acknowledged" @update:model-value="(v) => acknowledged = !!v" />
        <span>{{ t('admin.twofa.recovery.acknowledge') }}</span>
      </label>

      <div class="flex justify-end mt-4">
        <Button class="mx-action" :disabled="!acknowledged" @click="close">
          {{ t('admin.twofa.recovery.confirmClose') }}
        </Button>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>

<style scoped>
/* MXAI: 直角发丝描边 + 主色 focus */
input,
textarea,
[role='combobox'] {
  border-radius: 0;
}

input:focus-visible,
textarea:focus-visible,
[role='combobox']:focus-visible {
  border-color: hsl(var(--primary) / 0.6);
  box-shadow: 0 0 0 1px hsl(var(--primary) / 0.35);
}
</style>
