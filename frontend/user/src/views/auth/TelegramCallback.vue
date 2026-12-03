<template>
  <div class="min-h-[50vh] flex items-center justify-center px-6 py-12 text-center">
    <div v-if="loading" class="mx-panel mx-corner px-8 py-6">
      <p class="mx-label">{{ t('auth.telegramCallback.processing') }}</p>
    </div>
    <div v-else-if="errMsg" class="mx-panel mx-corner space-y-3 px-8 py-6">
      <p class="font-mono text-[11px] tracking-tight text-danger">{{ errMsg }}</p>
      <RouterLink to="/auth/login" class="font-mono text-[11px] uppercase tracking-[0.16em] text-primary underline-offset-4 transition-colors hover:underline">{{ t('auth.telegramCallback.backToLogin') }}</RouterLink>
    </div>
    <InviteCodeDialog @success="continueAfterLogin" @cancel="cancelInvite" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import InviteCodeDialog from '../../components/InviteCodeDialog.vue'
import { useTelegramCallback } from '../../composables/useTelegramCallback'

const { t } = useI18n()

const { loading, errMsg, continueAfterLogin, cancelInvite } = useTelegramCallback()
</script>
