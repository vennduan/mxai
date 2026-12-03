<template>
  <div class="flex min-h-[60vh] items-center justify-center px-4 py-12">
    <Card class="mx-corner w-full max-w-[420px] p-9">
      <div v-if="loading" class="grid justify-items-center gap-4 text-center">
        <span
          class="h-9 w-9 animate-spin rounded-sm border-[3px] border-border border-t-primary motion-reduce:animate-none"
          aria-hidden="true"
        ></span>
        <p class="font-mono text-[12px] text-muted-foreground">
          {{ t('auth.googleCallback.processing') }}
        </p>
      </div>
      <div v-else-if="errMsg" class="grid justify-items-center gap-4 text-center">
        <AlertCircle class="h-9 w-9 text-danger" />
        <p class="font-mono text-[12.5px] font-bold text-danger">{{ errMsg }}</p>
        <Button as-child variant="outline" size="sm">
          <RouterLink :to="retryPath">{{ t('auth.googleCallback.back') }}</RouterLink>
        </Button>
      </div>
    </Card>
    <InviteCodeDialog @success="continueAfterLogin" @cancel="cancelInvite" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import InviteCodeDialog from '../../../components/InviteCodeDialog.vue'
import { AlertCircle } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { useGoogleRedirectCallback } from '../../../composables/useGoogleRedirectCallback'

const { t } = useI18n()
const { loading, errMsg, retryPath, continueAfterLogin, cancelInvite } = useGoogleRedirectCallback()
</script>
