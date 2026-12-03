<script setup lang="ts">
import { ref, watch } from 'vue'
import QRCode from 'qrcode'
import { useI18n } from 'vue-i18n'
import { adminAPI, type SetupTwoFAResponse } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Dialog, DialogScrollContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { notifyError, notifySuccess } from '@/utils/notify'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'enabled', recoveryCodes: string[]): void
}>()

const { t } = useI18n()
const setupData = ref<SetupTwoFAResponse | null>(null)
const qrDataUrl = ref('')
const code = ref('')
const loading = ref(false)
const submitting = ref(false)

const close = () => emit('update:open', false)

const init = async () => {
  loading.value = true
  setupData.value = null
  qrDataUrl.value = ''
  code.value = ''
  try {
    const res = await adminAPI.setup2FA()
    const data = res.data?.data as SetupTwoFAResponse
    setupData.value = data
    qrDataUrl.value = await QRCode.toDataURL(data.otpauth_url, { margin: 1, width: 240 })
  } catch (err: unknown) {
    // client.ts 已对业务错误做过 notifyError，仅在未通知过时再 fallback 提示
    if (!(err as { __notified?: boolean })?.__notified) {
      notifyError(t('admin.twofa.errors.setupFailed'))
    }
    close()
  } finally {
    loading.value = false
  }
}

const submit = async () => {
  if (code.value.length !== 6) {
    notifyError(t('admin.twofa.errors.codeFormat'))
    return
  }
  submitting.value = true
  try {
    const res = await adminAPI.enable2FA({ code: code.value })
    const data = res.data?.data as { recovery_codes: string[] }
    emit('enabled', data.recovery_codes)
    close()
  } catch (err: unknown) {
    if (!(err as { __notified?: boolean })?.__notified) {
      notifyError(t('admin.twofa.errors.enableFailed'))
    }
  } finally {
    submitting.value = false
  }
}

const copySecret = async () => {
  if (setupData.value?.secret) {
    await navigator.clipboard.writeText(setupData.value.secret)
    notifySuccess(t('admin.twofa.recovery.copied'))
  }
}

watch(
  () => props.open,
  (val) => {
    if (val) init()
  },
  { immediate: true },
)
</script>

<template>
  <Dialog :open="open" @update:open="(v) => emit('update:open', v)">
    <DialogScrollContent class="mx-panel mx-corner w-[calc(100vw-1rem)] max-w-md bg-card p-4 shadow-none sm:p-6 sm:rounded-sm">
      <DialogHeader>
        <DialogTitle class="font-mono text-sm uppercase tracking-[0.16em]">{{ t('admin.twofa.setup.title') }}</DialogTitle>
      </DialogHeader>

      <p class="text-sm text-muted-foreground">{{ t('admin.twofa.setup.description') }}</p>

      <div v-if="loading" class="py-8 text-center">
        <span class="mx-label-dim">{{ t('admin.twofa.setup.generating') }}</span>
      </div>

      <div v-else-if="setupData" class="space-y-4 pt-2">
        <div class="flex justify-center">
          <img :src="qrDataUrl" alt="QR" class="h-60 w-60 rounded-sm border border-border bg-white p-2" />
        </div>
        <div class="space-y-1">
          <Label class="mx-label-dim text-[11px]">{{ t('admin.twofa.setup.secretLabel') }}</Label>
          <div class="flex gap-2">
            <code class="flex-1 break-all rounded-sm border border-border bg-muted/40 px-3 py-2 font-mono text-xs">{{ setupData.secret }}</code>
            <Button type="button" variant="outline" size="sm" class="rounded-none" @click="copySecret">
              {{ t('admin.twofa.setup.copy') }}
            </Button>
          </div>
        </div>
        <div class="space-y-1">
          <Label for="totp-setup-code" class="mx-label-dim text-[11px]">{{ t('admin.twofa.setup.codeLabel') }}</Label>
          <Input
            id="totp-setup-code"
            v-model="code"
            inputmode="numeric"
            maxlength="6"
            placeholder="123456"
            autocomplete="one-time-code"
            class="rounded-none"
          />
        </div>
      </div>

      <div class="flex justify-end gap-2 pt-4">
        <Button variant="outline" class="rounded-none" @click="close" :disabled="submitting">
          {{ t('admin.common.cancel') }}
        </Button>
        <Button class="mx-action" @click="submit" :disabled="loading || submitting || code.length !== 6">
          {{ submitting ? t('admin.common.submitting') : t('admin.twofa.setup.confirm') }}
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
