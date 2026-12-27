import { ref } from 'vue'
import { getImageSrcSet, type ImageVariantTable } from '../utils/image'

/**
 * 商品图的 srcset 兜底。
 *
 * 服务端对「派生后不比原图小」的档位直接返回 404（档位的意义是省流量，
 * 派生出来反而更大就没有存在的意义）。浏览器挑档只按宽度，不知道哪个档位
 * 会被丢弃，所以前端必须能接住这次失败：去掉 srcset、让浏览器回落到
 * src 里的原图（而不是留一张裂图）。
 *
 * 用法（第二参可选：显式档位表，如 product.image_variants；有表用表、无表回落旧推导）：
 *   const { srcSetFor, markFailed } = useImageSrcSet()
 *   <img :src="url" :srcset="srcSetFor(url, product.image_variants) || undefined" @error="markFailed(url)" />
 */
export function useImageSrcSet() {
    const failed = ref<Set<string>>(new Set())

    const isFailed = (url: string): boolean => !!url && failed.value.has(url)

    // 标记这张图的档位不可用：之后不再为它生成 srcset。
    const markFailed = (url: string): void => {
        if (!url || failed.value.has(url)) return
        failed.value = new Set(failed.value).add(url)
    }

    const srcSetFor = (url: string, variants?: ImageVariantTable | null): string =>
        (isFailed(url) ? '' : getImageSrcSet(url, variants))

    return { isFailed, markFailed, srcSetFor }
}
