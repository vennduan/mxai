<template>
  <ol
    class="mx-panel flex items-center list-none px-3 py-3 sm:px-4"
    :aria-label="t('checkoutSteps.label')"
  >
    <template v-for="(step, idx) in steps" :key="step.key">
      <li
        class="flex items-center gap-2"
        :class="idx === 0 ? '' : 'flex-1'"
        :aria-current="step.status === 'current' ? 'step' : undefined"
      >
        <div
          v-if="idx > 0"
          aria-hidden="true"
          class="h-px flex-1 transition-colors"
          :class="step.status !== 'upcoming' ? 'bg-primary/70' : 'bg-border'"
        ></div>
        <div class="flex items-center gap-2 shrink-0">
          <span
            class="w-7 h-7 rounded-sm flex items-center justify-center font-mono text-xs border transition-colors"
            :class="step.status === 'done'
              ? 'border-primary/50 bg-primary/10 text-primary'
              : step.status === 'current'
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-border text-muted-foreground'"
          >
            <Check v-if="step.status === 'done'" class="w-3.5 h-3.5" :stroke-width="3" />
            <span v-else>{{ idx + 1 }}</span>
          </span>
          <span
            class="hidden sm:inline font-mono text-[11px] uppercase tracking-[0.18em]"
            :class="step.status === 'upcoming' ? 'text-muted-foreground' : 'text-foreground'"
          >
            {{ step.label }}
          </span>
        </div>
      </li>
    </template>
  </ol>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check } from 'lucide-vue-next'

type StepKey = 'cart' | 'checkout' | 'payment'
type StepStatus = 'done' | 'current' | 'upcoming'

const props = withDefaults(
  defineProps<{
    currentStep: StepKey
    stepKeys?: StepKey[]
  }>(),
  {
    stepKeys: () => ['cart', 'checkout', 'payment'],
  },
)

const { t } = useI18n()

const steps = computed(() => {
  const activeIdx = props.stepKeys.indexOf(props.currentStep)
  if (activeIdx < 0 && import.meta.env.DEV) {
    const brandWarn = (globalThis as any).console?.warn?.bind(console)
    brandWarn?.(`[CheckoutSteps] currentStep "${props.currentStep}" not found in stepKeys`, props.stepKeys)
  }
  return props.stepKeys.map((key, idx) => {
    const status: StepStatus = activeIdx < 0
      ? 'upcoming'
      : idx < activeIdx
        ? 'done'
        : idx === activeIdx
          ? 'current'
          : 'upcoming'
    return { key, label: t(`${key}.title`), status }
  })
})
</script>
