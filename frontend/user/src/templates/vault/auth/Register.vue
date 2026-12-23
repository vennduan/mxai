<template>
  <div class="flex min-h-[70vh] items-center justify-center px-4 py-12">
    <div class="w-full max-w-[480px]">
      <div class="mb-3.5 flex items-center justify-between px-1">
        <RouterLink to="/" class="inline-flex items-center gap-1.5 text-sm font-semibold text-muted-foreground transition-colors hover:text-primary">
          <ArrowLeft class="h-4 w-4" /> {{ t('auth.login.backHome') }}
        </RouterLink>
        <Badge variant="neutral" size="sm">{{ t('auth.register.title') }}</Badge>
      </div>

      <Card class="p-7 sm:p-9">
        <!-- 三态判定（item 600）：config 未到 → 中性占位；config 失败 → 可重试提示；
             config 到达且关闭注册 → 现状文案；config 到达且开放 → 表单。
             失败态绝不能复用「已关闭注册」文案，那时我们并不知道开关的值。 -->
        <div v-if="registrationGate.state === 'pending'" class="py-7 text-center" data-testid="registration-pending">
          <Loader2 class="mx-auto h-5 w-5 animate-spin text-muted-foreground" />
          <p class="mt-3 text-sm text-muted-foreground">{{ t('auth.register.loadingConfig') }}</p>
        </div>

        <Alert v-else-if="registrationGate.state === 'failed'" variant="destructive" class="text-center font-mono text-[12px]" data-testid="registration-failed">
          <AlertDescription class="block">
            <p class="text-sm font-medium">{{ t('auth.register.configUnavailable') }}</p>
            <button
              v-if="registrationGate.canRetry"
              type="button"
              class="mt-3 inline-block text-sm font-medium text-muted-foreground underline underline-offset-2 transition-colors hover:text-foreground disabled:opacity-60"
              :disabled="configFetching"
              @click="retryConfig"
            >
              {{ t('auth.common.retry') }}
            </button>
            <RouterLink to="/auth/login" class="mt-3 inline-block text-sm text-muted-foreground transition-colors hover:text-foreground">
              {{ t('auth.register.hasAccount') }}
            </RouterLink>
          </AlertDescription>
        </Alert>

        <div v-else-if="registrationGate.state === 'disabled'" class="py-7 text-center" data-testid="registration-disabled">
          <p class="text-sm text-muted-foreground">{{ t('auth.register.registrationDisabled') }}</p>
          <RouterLink to="/auth/login" class="mt-4 inline-block text-sm font-semibold text-primary hover:underline">
            {{ t('auth.register.hasAccount') }}
          </RouterLink>
        </div>

        <template v-else>
          <div class="mb-7 text-center">
            <p class="mx-label">{{ brandSiteName }}</p>
            <h1 class="mt-3 text-[30px] font-extrabold tracking-[-0.02em]">{{ t('auth.register.title') }}</h1>
            <p class="mt-2 text-sm text-muted-foreground">{{ t('auth.register.subtitle') }}</p>
          </div>

          <form class="grid gap-[18px]" @submit.prevent="handleRegister">
            <!-- 邀请码 -->
            <div v-if="inviteOnlyEnabled">
              <label class="mx-label-dim mb-2 flex items-center gap-1.5">
                <Ticket class="h-3.5 w-3.5 opacity-70" /> {{ t('auth.invite.codeLabel') }}
              </label>
              <Input v-model="inviteCode" type="text" required autocomplete="off" class="h-11" :placeholder="t('auth.invite.codePlaceholder')" />
              <p class="mt-1.5 text-xs text-muted-foreground">{{ t('auth.invite.registerHint') }}</p>
            </div>

            <!-- 邮箱 -->
            <div>
              <label class="mx-label-dim mb-2 flex items-center gap-1.5">
                <Mail class="h-3.5 w-3.5 opacity-70" /> {{ t('auth.register.emailLabel') }}
              </label>
              <div v-if="emailDomainSelectionRequired" class="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(9rem,auto)]">
                <Input
                  v-model="emailLocalPart"
                  type="text"
                  required
                  autocomplete="username"
                  class="h-11"
                  :class="{ 'ring-2 ring-destructive/50': formValidation.hasError('email') }"
                  :placeholder="t('auth.register.emailLocalPlaceholder')"
                  @blur="touchRegistrationEmail"
                />
                <Select v-model="selectedEmailDomain" @update:model-value="touchRegistrationEmail">
                  <SelectTrigger class="h-11 w-full" :class="{ 'ring-2 ring-destructive/50': formValidation.hasError('email') }">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem v-for="domain in allowedEmailDomains" :key="domain" :value="domain">@{{ domain }}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <Input
                v-else
                v-model="email"
                type="email"
                required
                class="h-11"
                :class="{ 'ring-2 ring-destructive/50': formValidation.hasError('email') }"
                :placeholder="t('auth.register.emailPlaceholder')"
                @blur="touchRegistrationEmail"
              />
              <p v-if="formValidation.hasError('email')" class="mt-1.5 font-mono text-[11.5px] text-danger">{{ formValidation.getError('email') }}</p>
              <p v-else-if="emailDomainSelectionRequired" class="mt-1.5 text-xs text-muted-foreground">{{ t('auth.register.emailDomainSelectHint') }}</p>
              <p v-else-if="emailDomainAllowlistEnabled" class="mt-1.5 text-xs text-muted-foreground">
                {{ allowedEmailDomains.length > 0
                  ? t('auth.register.allowedEmailDomainsHint', { domains: allowedEmailDomainsText })
                  : t('auth.register.noAllowedEmailDomainsHint') }}
              </p>
            </div>

            <!-- 密码 -->
            <div>
              <label class="mx-label-dim mb-2 flex items-center gap-1.5">
                <Lock class="h-3.5 w-3.5 opacity-70" /> {{ t('auth.register.passwordLabel') }}
              </label>
              <div class="relative">
                <Input
                  v-model="password"
                  :type="showPassword ? 'text' : 'password'"
                  required
                  class="h-11 pr-10"
                  :class="{ 'ring-2 ring-destructive/50': formValidation.hasError('password') }"
                  :placeholder="t('auth.register.passwordPlaceholder')"
                  @blur="formValidation.touchField('password', password)"
                />
                <button
                  type="button"
                  class="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
                  :aria-label="showPassword ? t('auth.common.hidePassword') : t('auth.common.showPassword')"
                  @click="showPassword = !showPassword"
                >
                  <EyeOff v-if="showPassword" class="h-4 w-4" /><Eye v-else class="h-4 w-4" />
                </button>
              </div>
              <p v-if="formValidation.hasError('password')" class="mt-1.5 font-mono text-[11.5px] text-danger">{{ formValidation.getError('password') }}</p>
              <div v-if="password && !formValidation.hasError('password')" class="mt-2 flex items-center gap-2">
                <div class="flex flex-1 gap-1.5">
                  <div class="h-1 flex-1 rounded-sm transition-colors" :class="passwordStrength === 'weak' ? 'bg-destructive' : passwordStrength === 'medium' ? 'bg-warm' : 'bg-success'" />
                  <div class="h-1 flex-1 rounded-sm transition-colors" :class="passwordStrength === 'medium' ? 'bg-warm' : passwordStrength === 'strong' ? 'bg-success' : 'bg-muted'" />
                  <div class="h-1 flex-1 rounded-sm transition-colors" :class="passwordStrength === 'strong' ? 'bg-success' : 'bg-muted'" />
                </div>
                <span class="font-mono text-[11px] font-bold" :class="passwordStrength === 'weak' ? 'text-danger' : passwordStrength === 'medium' ? 'text-warm' : 'text-success'">
                  {{ t(`formValidation.passwordStrength.${passwordStrength}`) }}
                </span>
              </div>
            </div>

            <!-- 图形验证 -->
            <div v-if="emailVerificationEnabled && sendCodeCaptchaEnabled">
              <label class="mx-label-dim mb-2 flex items-center gap-1.5">
                <ShieldCheck class="h-3.5 w-3.5 opacity-70" /> {{ t('auth.common.captchaLabel') }}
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

            <!-- 邮箱验证码 -->
            <div v-if="emailVerificationEnabled">
              <label class="mx-label-dim mb-2 flex items-center gap-1.5">
                <ShieldCheck class="h-3.5 w-3.5 opacity-70" /> {{ t('auth.register.codeLabel') }}
              </label>
              <div class="flex gap-2.5">
                <Input
                  v-model="code"
                  type="text"
                  required
                  class="h-11 min-w-0 flex-1"
                  :placeholder="t('auth.register.codePlaceholder')"
                />
                <Button type="button" variant="secondary" class="h-11 shrink-0 whitespace-nowrap px-5" :disabled="sending || countdown > 0" @click="handleSendCode">
                  {{ countdown > 0 ? t('auth.common.countdown', { seconds: countdown }) : t('auth.common.sendCode') }}
                </Button>
              </div>
            </div>

            <!-- 协议 -->
            <label class="flex items-start gap-3 rounded-md border border-border bg-secondary px-4 py-3 text-sm leading-6 text-muted-foreground">
              <input v-model="agreed" type="checkbox" class="mt-0.5 h-4 w-4 shrink-0 accent-[var(--ui-accent)]" />
              <span>
                {{ t('auth.register.agreementPrefix') }}
                <RouterLink to="/privacy" target="_blank" rel="noopener noreferrer" class="font-semibold text-primary hover:underline">{{ t('footer.privacy') }}</RouterLink>
                {{ t('auth.register.agreementAnd') }}
                <RouterLink to="/terms" target="_blank" rel="noopener noreferrer" class="font-semibold text-primary hover:underline">{{ t('footer.terms') }}</RouterLink>
              </span>
            </label>

            <Alert v-if="error" variant="destructive" class="text-center font-mono text-[12px]">
              <AlertDescription>{{ error }}</AlertDescription>
            </Alert>

            <Button type="submit" :disabled="userAuthStore.loading || !agreed" class="mx-action h-11 w-full font-bold">
              <UserPlus v-if="!userAuthStore.loading" class="h-4 w-4" />
              {{ userAuthStore.loading ? t('auth.register.creating') : t('auth.register.create') }}
            </Button>
          </form>
        </template>
      </Card>

      <div class="mt-4 text-center">
        <RouterLink :to="loginLink" class="text-sm text-muted-foreground transition-colors hover:text-foreground">{{ t('auth.register.hasAccount') }}</RouterLink>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Mail, Lock, ShieldCheck, Eye, EyeOff, UserPlus, Ticket, Loader2 } from 'lucide-vue-next'
import ImageCaptcha from '../../../components/captcha/ImageCaptcha.vue'
import TurnstileCaptcha from '../../../components/captcha/TurnstileCaptcha.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useRegister } from '../../../composables/useRegister'

const { t } = useI18n()

const {
  userAuthStore, brandSiteName,
  email, emailLocalPart, selectedEmailDomain, password, showPassword, code, agreed, inviteCode, inviteOnlyEnabled, loginLink,
  passwordStrength, error, sending, countdown,
  captchaPayload, turnstileToken, imageCaptchaRef, turnstileRef,
  captchaProvider, sendCodeCaptchaEnabled, turnstileSiteKey,
  registrationGate, configFetching, retryConfig,
  emailVerificationEnabled,
  emailDomainAllowlistEnabled, allowedEmailDomains, allowedEmailDomainsText, emailDomainSelectionRequired,
  touchRegistrationEmail, formValidation, handleCaptchaConfigStale, handleSendCode, handleRegister,
} = useRegister()

// imageCaptchaRef / turnstileRef 仅通过字符串模板 ref 绑定，显式标记避免 noUnusedLocals 误报。
void imageCaptchaRef
void turnstileRef
</script>
