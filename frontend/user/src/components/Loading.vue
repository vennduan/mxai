<template>
  <transition name="fade">
    <div v-if="loading"
      class="fixed inset-0 z-50 flex items-center justify-center theme-overlay backdrop-blur-xl transition-all duration-500">
      <div class="relative flex flex-col items-center gap-6">
        <!-- 终端式方框加载指示 -->
        <div class="relative h-16 w-16">
          <span class="absolute inset-0 border border-border"></span>
          <span class="absolute inset-0 border-t-2 border-r-2 border-primary animate-spin"></span>
          <span class="absolute inset-2 border border-primary/20"></span>
          <span class="absolute inset-0 flex items-center justify-center">
            <span class="mx-dot"></span>
          </span>
        </div>

        <!-- Text -->
        <div class="flex flex-col items-center gap-3">
          <div class="font-mono text-sm uppercase tracking-[0.32em] text-primary mx-glow animate-pulse">
            LOADING
          </div>
          <div class="flex gap-1.5 h-1">
            <div class="w-1.5 h-1.5 bg-primary animate-bounce delay-100"></div>
            <div class="w-1.5 h-1.5 bg-primary/70 animate-bounce delay-200"></div>
            <div class="w-1.5 h-1.5 bg-primary/40 animate-bounce delay-300"></div>
          </div>
        </div>
      </div>
    </div>
  </transition>
</template>

<script setup lang="ts">
defineProps<{
  loading: boolean
}>()
</script>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.3s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

.delay-100 {
  animation-delay: 0.1s;
}

.delay-200 {
  animation-delay: 0.2s;
}

.delay-300 {
  animation-delay: 0.3s;
}
</style>
