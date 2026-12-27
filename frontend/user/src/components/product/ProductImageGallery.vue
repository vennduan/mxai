<template>
  <div class="p-4 md:p-8 bg-card border-r border-border">
    <div class="mb-4 md:mb-6 relative group"
      @touchstart="onImageTouchStart"
      @touchend="onImageTouchEnd">
      <img v-if="currentImage" :src="detailImageSrc" :srcset="detailSrcSet || undefined"
        sizes="(min-width: 1536px) 684px, (min-width: 1280px) 555px, (min-width: 1024px) 426px, (min-width: 768px) 665px, (min-width: 480px) 88vw, 80vw"
        :alt="productTitle"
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
        <img :src="image" :srcset="thumbSrcSet(image) || undefined" sizes="(min-width: 1280px) 104px, (min-width: 1024px) 79px, (min-width: 768px) 127px, 64px" :alt="`Image ${index + 1}`" loading="lazy" class="w-full h-full object-cover" @error="markFailed(image)" />
      </div>
    </div>
  </div>
</template>


<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Image as ImageIcon } from 'lucide-vue-next'
import { getImageSrcSet, getImageVariantUrl, getLargestImageVariantUrl, type ImageVariantTable } from '../../utils/image'
import { useImageSrcSet } from '../../composables/useImageSrcSet'

const props = defineProps<{
  images: string[]
  currentImage: string
  productTitle: string
  imageVariants?: ImageVariantTable | null
}>()

// 详情页主图固定用 1600 档（约 570px 展示宽度下仍清晰），档位不存在时回落原图。
const detailVariantFailed = ref(false)
const detailImageSrc = computed(() => {
  if (detailVariantFailed.value) return props.currentImage
  return getLargestImageVariantUrl(props.currentImage, props.imageVariants)
    || getImageVariantUrl(props.currentImage, 1600)
    || props.currentImage
})
// 主图按 DPR 选档位：没有 srcset 时浏览器只会拿 src 里的 1600 档，
// DPR=1 的桌面端会白下载一整张大图。
const detailSrcSet = computed(() => {
  if (detailVariantFailed.value) return ''
  return getImageSrcSet(props.currentImage, props.imageVariants)
})
const onDetailImageError = () => {
  detailVariantFailed.value = true
}
watch(() => props.currentImage, () => {
  detailVariantFailed.value = false
})

// 缩略图实际只有 64px（桌面端约 104px），交给浏览器按 DPR 在档位目录里挑。
// 档位不可用时（服务端对不比原图小的档位回 404）去掉该缩略图的 srcset，回落原图。
const { srcSetFor, markFailed } = useImageSrcSet()
const thumbSrcSet = (image: string) => srcSetFor(image, props.imageVariants)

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
