/**
 * 获取完整的图片 URL
 * 如果传入的是相对路径（如 /uploads/xxx.png），则拼接 API 基础 URL
 * 如果传入的是完整 URL（如 http://...），则直接返回
 */
export function getImageUrl(path: string | undefined | null): string {
    if (!path) return ''

    // 如果已经是完整 URL，直接返回
    if (path.startsWith('http://') || path.startsWith('https://')) {
        return path
    }

    // 获取 API 基础 URL
    const apiBaseUrl = import.meta.env?.VITE_API_BASE_URL || ''

    // 确保路径以 / 开头
    const normalizedPath = path.startsWith('/') ? path : `/${path}`

    return `${apiBaseUrl}${normalizedPath}`
}

/**
 * 从 images 数组中获取第一张图片的完整 URL
 */
export function getFirstImageUrl(images: any): string {
    if (!images) return ''

    let imageUrl = ''

    if (Array.isArray(images)) {
        imageUrl = images[0] || ''
    } else if (images.images && Array.isArray(images.images)) {
        imageUrl = images.images[0] || ''
    }

    return getImageUrl(imageUrl)
}

/**
 * 后端上传时生成的缩略档位宽度，与 internal/shared/imagevariant.Widths 保持一致。
 *
 * 这是「后端档位目录」在前端的镜像，只用于两处：
 *   1. 契约测试（internal/shared/imagevariant 的 TestFrontendRequestsOnlyCatalogWidths）
 *      据此核对前端不会请求目录外的宽度；
 *   2. 形态断言（升序 / 相邻比值 ≤ 1.5 / 覆盖展示宽度 × DPR）。
 *
 * **srcset 生成不再消费它**：某档能否被服务端提供取决于原图真实像素宽度，前端拿不到，
 * 因此不能据此列表凭空推导档位（见 getImageSrcSet 的说明），只能消费后端显式档位表。
 *
 * 档位按「展示宽度 × DPR」铺：相邻两档比值 ≤ 1.5，浏览器按 DPR 落到哪一档，
 * 实际下载的像素宽度都落在 CSS 像素 × DPR 的 ~1.2 倍以内。
 */
export const IMAGE_VARIANT_WIDTHS = [64, 96, 128, 160, 192, 240, 288, 384, 480, 640, 768, 960, 1280, 1600] as const

/**
 * 会生成档位的扩展名白名单。
 *
 * 与后端 `internal/modules/upload/application/render.go` 的 `isDerivableImage` 保持一致；
 * **改一边必须改另一边**：后端只派生 jpeg/png，若前端在这里多列格式（如 webp/gif），
 * 每次加载都会先请求一个不存在的档位、吃一次 404，再回落原图。
 *
 * 不列 `.jpeg`：上传阶段已把 `.jpeg` 归一成 `.jpg`，新图的 `.jpeg` 永远不会命中；
 * 唯一会命中的是归一之前上传的老图，而那些老图没有档位，列上只会多一次 404。
 */
const VARIANT_SOURCE_EXTENSIONS = [".jpg", ".png"] as const

function supportsImageVariants(path: string): boolean {
    const dot = path.lastIndexOf(".")
    if (dot < 0) return false
    const ext = path.slice(dot).toLowerCase()
    return (VARIANT_SOURCE_EXTENSIONS as readonly string[]).includes(ext)
}

/**
 * 带上传进度的 multipart POST（user 侧使用）。
 * fetch 没有上传进度事件，无法区分「上传中」与「服务端处理中」，因此用 XHR。
 */
export function postMultipartWithProgress(
    url: string,
    body: FormData,
    options: {
        headers?: Record<string, string>
        onProgress?: (percent: number) => void
    } = {},
): Promise<{ status: number; payload: any }> {
    return new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest()
        xhr.open('POST', `${import.meta.env.VITE_API_BASE_URL || ''}${url}`)
        xhr.timeout = 60000
        for (const [key, value] of Object.entries(options.headers ?? {})) {
            if (value) xhr.setRequestHeader(key, value)
        }
        xhr.upload.onprogress = (event) => {
            if (!options.onProgress || !event.lengthComputable) return
            options.onProgress(event.total > 0 ? Math.round((event.loaded / event.total) * 100) : 0)
        }
        xhr.onload = () => {
            let payload: any = null
            try {
                payload = JSON.parse(xhr.responseText)
            } catch {
                payload = null
            }
            resolve({ status: xhr.status, payload })
        }
        xhr.onerror = () => reject(new Error('network_error'))
        xhr.ontimeout = () => reject(new Error('timeout'))
        xhr.send(body)
    })
}

/**
 * 从原图路径推导某个宽度的档位路径。
 * 只对本站 /uploads/ 下的上传图生效（档位名形如 uuid-480.jpg）；
 * 外部域名或非上传路径返回空串，调用方据此跳过 srcset。
 * 入参既可以是 /uploads/... 相对路径，也可以是 getImageUrl() 解析后的绝对 URL。
 */
export function getImageVariantUrl(path: string | undefined | null, width: number): string {
    if (!path) return ''
    const trimmed = path.split('?')[0] ?? ''

    // 只认本站上传目录：相对路径 /uploads/... 或同源绝对 URL（API 前缀 + /uploads/）。
    const marker = '/uploads/'
    const index = trimmed.indexOf(marker)
    if (index < 0) return ''

    const prefix = trimmed.slice(0, index)
    const uploadPath = trimmed.slice(index)
    // 用可选链读 env：Node 单测里没有 Vite 注入的 import.meta.env，取值等价于空串（同源）。
    const apiBaseUrl = import.meta.env?.VITE_API_BASE_URL || ''
    if (prefix !== apiBaseUrl) return ''

    // 该格式不派生档位（webp/gif 等）：直接返回空串，调用方不生成 srcset，
    // 避免每次加载都先打一个必然 404 的档位请求。
    if (!supportsImageVariants(uploadPath)) return ''

    const dot = uploadPath.lastIndexOf('.')
    if (dot <= uploadPath.lastIndexOf('/')) return ''

    return `${prefix}${uploadPath.slice(0, dot)}-${width}${uploadPath.slice(dot)}`
}

/**
 * 显式档位表的一项，与后端 shared/imagevariant.VariantRef 对齐（item 983 方案 A）。
 */
export interface ImageVariantRef {
    width: number
    url: string
    format: string
}

/** 以原图 URL 为键的显式档位表（公开商品接口的 image_variants 字段）。 */
export type ImageVariantTable = Record<string, ImageVariantRef[]>

/** 档位 format → MIME 类型；未知格式返回空串（不参与 srcset）。 */
export function getImageVariantMimeType(format: string | undefined | null): string {
    switch ((format || '').toLowerCase()) {
        case 'webp':
            return 'image/webp'
        case 'png':
            return 'image/png'
        case 'jpeg':
        case 'jpg':
            return 'image/jpeg'
        default:
            return ''
    }
}

/** 取路径里 /uploads/ 之后的部分，用来对齐「表里的相对 URL」与「组件里的绝对 URL」。 */
function uploadRelativePath(path: string): string {
    const trimmed = path.split('?')[0] ?? ''
    const index = trimmed.indexOf('/uploads/')
    return index >= 0 ? trimmed.slice(index) : ''
}

/**
 * 从显式档位表里取某张原图的档位列表。
 * 表可能以相对 URL（/uploads/...）为键，而组件传入的可能是拼了 API 前缀的绝对 URL，
 * 因此先精确匹配，再按 /uploads/ 后缀归一匹配。取不到返回空数组（调用方回落后缀推导）。
 */
export function resolveImageVariants(
    path: string | undefined | null,
    table?: ImageVariantTable | null,
): ImageVariantRef[] {
    if (!path || !table) return []
    const direct = table[path]
    if (Array.isArray(direct) && direct.length > 0) return direct
    const relative = uploadRelativePath(path)
    if (!relative) return []
    const normalized = table[relative]
    if (Array.isArray(normalized) && normalized.length > 0) return normalized
    for (const [key, refs] of Object.entries(table)) {
        if (uploadRelativePath(key) === relative && Array.isArray(refs) && refs.length > 0) {
            return refs
        }
    }
    return []
}

/**
 * 生成 img 的 srcset 字符串。
 *
 * **只消费后端显式档位表（image_variants）**，不再按原图后缀推导档位。
 *
 * 为什么不回落推导（item 1086 收尾）：服务端「某个档位是否存在」取决于原图的真实
 * 像素宽度——`RenderTierFormat` 对「目标宽度 ≥ 原图宽度」以及「派生结果不比原图小」
 * 一律返回 404（imagevariant.ErrTierNotSmaller）。前端只有 URL，拿不到原图宽度，
 * 因此不存在任何「固定宽度子集」能保证服务端一定提供（连 64 都可能对一张极小图 404）。
 * 能给出「服务端承诺存在」的档位的唯一来源，是后端按磁盘实际文件生成的显式档位表
 * （varianttable.Provider）：表里出现某档 ⇔ 该档文件已落盘且严格小于原图。
 *
 * 而 provider 只在图**没有任何可服务档位**时才不产出该图的表项（不可派生格式、
 * 外部 URL、原图缺失、或所有档都会 404）。也就是说：无表时按后缀推导出来的每个
 * URL 必然 404——这正是「srcset 兜底与盘上实档不一致」的根因。所以这里无表即返回
 * 空串，组件据此不给 `<img>` 设 srcset，浏览器直接用 `src` 里的原图（不产生 404 请求，
 * 也不再依赖 `markFailed` 事后兜底）。
 */
export function getImageSrcSet(
    path: string | undefined | null,
    table?: ImageVariantTable | null,
): string {
    if (!path) return ''
    const explicit = resolveImageVariants(path, table)
        .filter((ref) =>
            ref
            && typeof ref.url === 'string'
            && ref.url.length > 0
            && Number.isFinite(ref.width)
            && ref.width > 0
            && getImageVariantMimeType(ref.format) !== '',
        )
        .slice()
        .sort((a, b) => a.width - b.width)
    if (explicit.length === 0) return ''
    return explicit.map((ref) => `${getImageUrl(ref.url)} ${ref.width}w`).join(', ')
}

/** 从显式档位表里取最宽的一档 URL（详情页主图 src 兜底）；无表/无档返回空串。 */
export function getLargestImageVariantUrl(
    path: string | undefined | null,
    table?: ImageVariantTable | null,
): string {
    const refs = resolveImageVariants(path, table).filter((ref) =>
        ref
        && typeof ref.url === 'string'
        && ref.url.length > 0
        && Number.isFinite(ref.width)
        && ref.width > 0
        && getImageVariantMimeType(ref.format) !== '',
    )
    if (refs.length === 0) return ''
    let best = refs[0]!
    for (const ref of refs) {
        if (ref.width > best.width) best = ref
    }
    return getImageUrl(best.url)
}
