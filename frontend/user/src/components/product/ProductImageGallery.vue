<template>
  <div class="p-4 md:p-8 bg-card border-r border-border">
    <div class="mb-4 md:mb-6 relative group"
      @touchstart="onImageTouchStart"
      @touchend="onImageTouchEnd">
      <img v-if="currentImage" :src="detailImageSrc" :alt="productTitle"
        class="w-full aspect-[4/3] object-cover rounded-sm border border-border relative z-10" @error="onDetailImageError" />
      <div v-else
        class="w-full aspect-[4/3] bg-secondary rounded-sm border border-border flex items-center justify-center relative z-10">
        <ImageIcon class="w-16 h-16 text-muted-foreground" :stroke-width="1.5" />
      </div>
    </div>

    <!-- Thumbnail Gallery: horizontal scroll on mobile, grid on desktop -->
    <div v-if="images.length > 1" class="flex md:grid md:grid-cols-5 gap-2 overflow-x-auto md:overflow-visible pb-2 md:pb-0 -mx-1 px-1 snap-x snap-mandatory">
      <div v-for="(image, index) in images" :key="index" @click="$emit('update:currentImage', image)"
        class="mx-press cursor-pointer rounded-sm overflow-hidden border transition-all duration-200 shrink-0 w-16 h-16 md:w-auto md:h-auto md:aspect-square snap-start"
        :class="currentImage === image ? 'border-primary opacity-100' : 'border-border opacity-60 hover:opacity-100 hover:border-primary/50'">
        <img :src="image" :srcset="thumbSrcSet(image) || undefined" sizes="64px" :alt="`Image ${index + 1}`" loading="lazy" class="w-full h-full object-cover" />
      </div>
    </div>
  </div>
</template>


<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Image as ImageIcon } from 'lucide-vue-next'
import { getImageSrcSet, getImageVariantUrl } from '../../utils/image'

const props = defineProps<{
  images: string[]
  currentImage: string
  productTitle: string
}>()

// 详情页主图固定用 1600 档（约 570px 展示宽度下仍清晰），档位不存在时回落原图。
const detailVariantFailed = ref(false)
const detailImageSrc = computed(() => {
  if (detailVariantFailed.value) return props.currentImage
  return getImageVariantUrl(props.currentImage, 1600) || props.currentImage
})
const onDetailImageError = () => {
  detailVariantFailed.value = true
}
watch(() => props.currentImage, () => {
  detailVariantFailed.value = false
})

// 缩略图实际只有 64px，按 480 档取；无档位时返回空串，浏览器退回 src 原图。
const thumbSrcSet = (image: string) => getImageSrcSet(image, [480])

const emit = defineEmits<{
  'update:currentImage': [value: string]
}>()

// Image touch swipe
let touchStartX = 0
const onImageTouchStart = (e: TouchEvent) => {
  touchStartX = e.touches[0]?.clientX ?? 0
}
const onImageTouchEnd = (e: TouchEvent) => {
  const touchEndX = e.changedTouches[0]?.clientX ?? 0
  const diff = touchStartX - touchEndX
  if (Math.abs(diff) < 50) return
  if (props.images.length <= 1) return
  const currentIdx = props.images.indexOf(props.currentImage)
  if (currentIdx === -1) return
  if (diff > 0) {
    // Swipe left -> next
    emit('update:currentImage', props.images[(currentIdx + 1) % props.images.length] ?? '')
  } else {
    // Swipe right -> prev
    emit('update:currentImage', props.images[(currentIdx - 1 + props.images.length) % props.images.length] ?? '')
  }
}
</script>
