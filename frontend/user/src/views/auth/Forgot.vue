<template>
  <div class="relative flex min-h-screen items-center justify-center bg-background text-foreground theme-auth-page px-4 py-16 sm:px-6">
    <div class="relative z-10 w-full max-w-lg">
      <div class="mb-4 flex items-center justify-between px-1">
        <Button as-child variant="ghost" size="sm" class="gap-1">
          <router-link to="/">
            <ArrowLeft class="h-4 w-4" />
            {{ t('auth.login.backHome') }}
          </router-link>
        </Button>
        <Badge variant="neutral" size="sm">
          {{ t('auth.forgot.title') }}
        </Badge>
      </div>

      <div class="mx-panel p-7 sm:p-9">
        <div class="mb-8 text-center">
          <p class="mx-label mx-glow">{{ brandSiteName }}</p>
          <h1 class="mt-3 text-3xl font-black tracking-tight text-foreground">{{ t('auth.forgot.title') }}</h1>
          <p class="mt-2 text-sm text-muted-foreground">{{ t('auth.forgot.subtitle') }}</p>
          <hr class="mx-divider mt-6" />
        </div>

        <Alert v-if="authConfigHint === 'configUnavailable'" variant="destructive" class="text-center font-mono text-[11px] tracking-tight">
          <AlertDescription class="block">
            <p class="text-sm font-medium">{{ t('auth.forgot.configUnavailable') }}</p>
            <button
              v-if="authConfigRetryable"
              type="button"
              class="mt-3 inline-block text-sm font-medium text-muted-foreground underline underline-offset-2 transition-colors hover:text-foreground"
              @click="retryConfig"
            >
              {{ t('auth.common.retry') }}
            </button>
            <router-link to="/auth/login" class="mt-3 inline-block text-muted-foreground transition-colors hover:text-foreground text-sm">
              {{ t('auth.forgot.backLogin') }}
            </router-link>
          </AlertDescription>
        </Alert>

        <Alert v-else-if="authConfigHint === 'verificationOff'" variant="destructive" class="text-center font-mono text-[11px] tracking-tight">
          <AlertDescription class="block">
            <p class="text-sm font-medium">{{ t('auth.forgot.disabled') }}</p>
            <router-link to="/auth/login" class="mt-3 inline-block text-muted-foreground transition-colors hover:text-foreground text-sm">
              {{ t('auth.forgot.backLogin') }}
            </router-link>
          </AlertDescription>
        </Alert>

        <form v-else-if="emailVerificationEnabled" class="space-y-6" @submit.prevent="handleReset">
          <div>
            <label class="mx-label-dim mb-2 flex items-center gap-1.5">
              <Mail class="h-3.5 w-3.5 opacity-60" />
              {{ t('auth.forgot.emailLabel') }}
            </label>
            <Input
              v-model="email"
              type="email"
              required
              class="h-11"
              :placeholder="t('auth.forgot.emailPlaceholder')"
            />
          </div>

          <div v-if="sendCodeCaptchaEnabled">
            <label class="mx-label-dim mb-2 flex items-center gap-1.5">
              <ShieldCheck class="h-3.5 w-3.5 opacity-60" />
              {{ t('auth.common.captchaLabel') }}
            </label>
            <ImageCaptcha
              v-if="captchaProvider === 'image'"
              ref="imageCaptchaRef"
              v-model="captchaPayload"
              :disabled="sending || countdown > 0"
              @config-stale="handleCaptchaConfigStale"
            />
            <TurnstileCaptcha
              v-else-if="captchaProvider === 'turnstile'"
              ref="turnstileRef"
              v-model="turnstileToken"
              :site-key="turnstileSiteKey"
            />
          </div>

          <div>
            <label class="mx-label-dim mb-2 flex items-center gap-1.5">
              <ShieldCheck class="h-3.5 w-3.5 opacity-60" />
              {{ t('auth.forgot.codeLabel') }}
            </label>
            <div class="flex flex-col gap-2 sm:flex-row">
              <Input
                v-model="code"
                type="text"
                required
                class="h-11 min-w-0 flex-1"
                :placeholder="t('auth.forgot.codePlaceholder')"
              />
              <Button
                type="button"
                variant="outline"
                class="h-11 whitespace-nowrap"
                @click="handleSendCode"
                :disabled="sending || countdown > 0"
              >
                {{ countdown > 0 ? t('auth.common.countdown', { seconds: countdown }) : t('auth.common.sendCode') }}
              </Button>
            </div>
          </div>

          <div>
            <label class="mx-label-dim mb-2 flex items-center gap-1.5">
              <KeyRound class="h-3.5 w-3.5 opacity-60" />
              {{ t('auth.forgot.newPasswordLabel') }}
            </label>
            <Input
              v-model="newPassword"
              type="password"
              required
              class="h-11"
              :placeholder="t('auth.forgot.newPasswordPlaceholder')"
            />
          </div>

          <Alert v-if="error" variant="destructive" class="text-center">
            <AlertDescription class="font-mono text-[11px] tracking-tight">{{ error }}</AlertDescription>
          </Alert>

          <Button type="submit" :disabled="userAuthStore.loading" class="mx-action h-11 w-full font-bold">
            <RotateCw v-if="!userAuthStore.loading" class="h-4 w-4" />
            {{ userAuthStore.loading ? t('auth.forgot.submitting') : t('auth.forgot.submit') }}
          </Button>
        </form>
      </div>

      <div class="mt-4 text-center">
        <router-link
          to="/auth/login"
          class="text-muted-foreground transition-colors hover:text-foreground text-sm"
        >
          {{ t('auth.forgot.backLogin') }}
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ImageCaptcha from '../../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../../components/captcha/TurnstileCaptcha.vue'
import { ArrowLeft, Mail, ShieldCheck, KeyRound, RotateCw } from 'lucide-vue-next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useForgot } from '../../composables/useForgot'

const { t } = useI18n()

const {
  userAuthStore, brandSiteName, emailVerificationEnabled,
  authConfigHint, authConfigRetryable, retryConfig,
  email, code, newPassword, error, sending, countdown,
  captchaPayload, turnstileToken, imageCaptchaRef, turnstileRef,
  captchaProvider, sendCodeCaptchaEnabled, turnstileSiteKey,
  handleCaptchaConfigStale, handleSendCode, handleReset,
} = useForgot()

// imageCaptchaRef / turnstileRef 仅通过字符串模板 ref 绑定，显式标记避免 noUnusedLocals 误报。
void imageCaptchaRef
void turnstileRef
</script>
