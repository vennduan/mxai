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
    const apiBaseUrl = import.meta.env.VITE_API_BASE_URL || ''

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
 * 后端上传时生成的缩略档位宽度，与 internal/shared/imagevariant 保持一致。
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
 * 生成 img 的 srcset 字符串（只含本站上传图的档位）。
 * 老图只有原图、没有档位时这里仍会生成 URL，浏览器加载失败后由组件回落到原图。
 */
export function getImageSrcSet(
    path: string | undefined | null,
    widths: readonly number[] = IMAGE_VARIANT_WIDTHS,
): string {
    if (!path) return ''
    const entries: string[] = []
    for (const width of widths) {
        const url = getImageVariantUrl(path, width)
        if (url) entries.push(`${url} ${width}w`)
    }
    return entries.join(', ')
}