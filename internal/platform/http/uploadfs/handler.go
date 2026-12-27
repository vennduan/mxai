// Package uploadfs 服务 /uploads 下的本地上传文件。
//
// 不能只用 Group 中间件挂 http.FileServer：中间件无法区分响应状态，
// 404 也会带上缓存头，客户端和中间缓存会把「暂时不存在的图片」缓存很久。
// 这里先确认文件存在且是普通文件，命中后才设置缓存头，404 完全不设。
//
// 档位请求（形如 xxx-480.jpg / xxx-480.webp）分三种结果：
//   - 200：提供该档（上传期已派生，或这里在请求期补派生并落盘缓存，见 serveDerivedVariant）；
//   - 404：该档不存在且补派生出来不比原图小（档位没有存在意义，见 imagevariant.ErrTierNotSmaller）；
//   - 404：该档不存在且原图不可派生（WebP 档对带透明通道的 PNG 也不提供）。
//
// 档位扩展名不再等于原图扩展名（x.png → x-480.webp），因此补派生按
// imagevariant.SourceExtensionsForTier 探测原图，并按档位扩展名决定编码格式：
// 老前端按后缀推导的 -480.png/-480.jpg 仍按 PNG/JPEG 编码（向后兼容），
// 显式档位表的 -480.webp 按 WebP 编码。
//
// 前端要能处理 404：图片加载失败时去掉 srcset、回落原图。
package uploadfs

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/dujiao-next/internal/shared/imagevariant"
)

// CacheControl 只用于成功响应（200/206/304）。
// 上传内容可变（用户换图要立刻生效），因此不加 immutable，仅 7 天缓存 + 过期后后台校验。
const CacheControl = "public, max-age=604800, stale-while-revalidate=86400"

// inlineExtensions 是可以内联显示的白名单，其余一律强制下载。
//
// 键是扩展名而非 MIME：mime.TypeByExtension 的取值随 Go 版本变化（例如 Go 1.26
// 把 .webm 认成 audio/webm，1.27 改成 video/webm 并把 audio 还给 .weba），
// 若按 MIME 白名单判定，同样的代码在不同 Go 版本下行为不同；而且
// http.ServeContent 还会按运行时 mime 表再推断一次 Content-Type，
// 只改 Content-Disposition 会留下「放行了但 Content-Type 是错的」半修状态。
// 这里一张表同时决定「放不放行」和「发什么 Content-Type」，不依赖运行时 mime 表。
//
// 不能反向列黑名单：浏览器认得的扩展名远多于能列全的
// （.mht/.xht/.shtml/.hta/...），漏一个就多一条执行路径。
// image/svg+xml 故意不在白名单里——SVG 能内嵌脚本，必须下载。
// 不在表里的扩展名一律强制下载（含无扩展名）。
var inlineExtensions = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".mp4":  "video/mp4",
	".webm": "video/webm",
}

// Handler 是按状态区分缓存的静态文件处理器。
type Handler struct {
	root http.Dir
	// rootPath 是 uploads 目录的磁盘路径：补派生要把档位写回原图旁边。
	rootPath string
	// slots 限制同时进行的档位补派生数量（解码原图吃 CPU，2 核机器上不能放开）。
	slots chan struct{}
}

// 同时补派生的上限，与 2 核部署机匹配。
const variantDerivationConcurrency = 2

// 补派生的排队上限：超过就直接回原图，不制造 404。
const variantDerivationTimeout = 10 * time.Second

// 参与补派生的原图大小上限（上传本身限 10MB，这里留一点余量）。
const maxDerivableOriginalSize = 32 << 20

// New 返回服务 root 目录的 Handler。
func New(root string) *Handler {
	return &Handler{
		root:     http.Dir(root),
		rootPath: root,
		slots:    make(chan struct{}, variantDerivationConcurrency),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 安全头与状态无关：404 也照样带上，避免上传内容在站点源下执行脚本。
	header := w.Header()
	header.Set("Content-Security-Policy", "sandbox; script-src 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	if contentType, inline := inlineExtensions[strings.ToLower(path.Ext(r.URL.Path))]; inline {
		// 显式设置，避免 http.ServeContent 按运行时 mime 表再推断一次：
		// 那份表随 Go 版本变化，会让 .webm 之类的取值在不同版本下不一致。
		header.Set("Content-Type", contentType)
	} else {
		// 认不出的格式一律不给浏览器渲染机会，这是有意设计（不是漏判）。
		header.Set("Content-Disposition", "attachment")
	}

	name := path.Base(r.URL.Path)
	file, err := h.root.Open(r.URL.Path)
	if err != nil {
		// 档位文件可能还没生成（老图没有档位、上传时因原图太窄跳过了更宽的档位）：
		// 这里按后端档位目录补派生，保证「请求的档位一定存在」。
		if h.serveDerivedVariant(w, r) {
			return
		}
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	// 档位文件不比原图小就不提供：
	// 老上传（在本规则之前）写出的档位可能比原图还大，继续提供等于让浏览器
	// 为「更窄的尺寸」下载一个更大的文件。
	if h.tierNotSmallerThanOriginal(r.URL.Path, name, info.Size()) {
		http.NotFound(w, r)
		return
	}
	header.Set("Cache-Control", CacheControl)
	header.Set("ETag", etag(info))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

// serveDerivedVariant 处理「档位文件不存在」的请求：按后端档位目录补派生并回 200。
//
// 规则全部来自 internal/shared/imagevariant（档位目录、命名、渲染）：
//   - 请求的文件名必须形如 <base>-<width>.<ext>，且 width 在档位目录内；
//   - 原图必须存在、可派生（jpg/jpeg/png）；
//   - 不放大：目标宽度超过原图宽度时用原图本身；
//   - 派生结果落盘缓存（原图旁边），下次请求直接命中文件。
//
// 降级路径（都返回 200，前端不需要判断）：
//   - 排队超时：回原图字节；
//   - 原图解码内存超限（imagevariant.ErrPixelLimitExceeded）：回原图字节，不解码。
//
// 返回 true 表示已经应答，调用方不要再写 404。
func (h *Handler) serveDerivedVariant(w http.ResponseWriter, r *http.Request) bool {
	name := path.Base(r.URL.Path)
	base, width, ext, ok := imagevariant.ParseTierName(name)
	if !ok {
		return false
	}
	if !imagevariant.IsCanonicalWidth(width) {
		return false
	}
	format, ok := imagevariant.FormatForExtension(ext)
	if !ok {
		return false
	}
	// 只允许从原图派生，不允许从档位派生档位。
	// 末段是全数字的 UUID 原图（如 …-532600630868.png）会被 ParseTierStem 误判为
	// 档位主干，必须再校验宽度在档位目录内，与 DerivedTierNames 的守卫一致。
	if _, width, isTier := imagevariant.ParseTierStem(base); isTier && imagevariant.IsCanonicalWidth(width) {
		return false
	}

	dir := path.Dir(r.URL.Path)
	file, info, _, err := h.findTierOriginal(dir, base, ext)
	if err != nil {
		return false
	}
	defer file.Close()
	if info.Size() > maxDerivableOriginalSize {
		return false
	}
	original, err := io.ReadAll(file)
	if err != nil {
		return false
	}

	timer := time.NewTimer(variantDerivationTimeout)
	defer timer.Stop()
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-timer.C:
		// 排队超时：直接回原图字节。宁可多传一点数据，也不让详情页拿到 404。
		h.serveBytes(w, r, name, original, info.ModTime())
		return true
	}

	tier, err := imagevariant.RenderTierFormat(original, width, format)
	if err != nil {
		if errors.Is(err, imagevariant.ErrTierNotSmaller) || errors.Is(err, imagevariant.ErrAlphaNotSupported) {
			// 派生出来不比原图小 / 透明图不出 WebP：不提供该档（404），前端会回落原图。
			return false
		}
		if errors.Is(err, imagevariant.ErrPixelLimitExceeded) {
			// 解码内存超限：不解码，直接回原图字节。
			// 宁可多传字节，也不让一张超大图把容器内存打爆（降级路径必须保留）。
			h.serveBytes(w, r, name, original, info.ModTime())
			return true
		}
		// 原图损坏/解不开：这一档没法派生，交给调用方回 404。
		return false
	}
	h.cacheVariant(dir, name, tier.Data)
	h.serveBytes(w, r, name, tier.Data, info.ModTime())
	return true
}

// findTierOriginal 按档位后缀查找对应原图（候选扩展名来自 SourceExtensionsForTier）。
// 返回打开的文件（调用方负责 Close）、文件元信息与命中的原图扩展名。
func (h *Handler) findTierOriginal(dir, base, tierExt string) (http.File, os.FileInfo, string, error) {
	var lastErr error
	for _, originalExt := range imagevariant.SourceExtensionsForTier(tierExt) {
		file, err := h.root.Open(path.Join(dir, base+originalExt))
		if err != nil {
			lastErr = err
			continue
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			lastErr = err
			continue
		}
		if info.IsDir() {
			_ = file.Close()
			lastErr = fmt.Errorf("tier original is a directory: %s%s", base, originalExt)
			continue
		}
		return file, info, originalExt, nil
	}
	if lastErr == nil {
		lastErr = os.ErrNotExist
	}
	return nil, nil, "", lastErr
}

// tierNotSmallerThanOriginal 判断「请求的档位文件」是否不比原图小。
//
// 只对档位文件生效（原图本身永远返回 false）。比较用文件大小即可，
// 不必解码：档位与原图都是同一张图的编码产物，字节数即体积。
func (h *Handler) tierNotSmallerThanOriginal(urlPath, name string, tierSize int64) bool {
	base, _, ext, ok := imagevariant.ParseTierName(name)
	if !ok {
		return false
	}
	// 只允许从原图派生，不允许从档位派生档位。
	// 与 serveDerivedVariant 同理：末段全数字的 UUID 原图（如 …-532600630868.png）
	// 不能被 ParseTierStem 误判为档位，需再校验宽度在档位目录内。
	if _, tierWidth, isTier := imagevariant.ParseTierStem(base); isTier && imagevariant.IsCanonicalWidth(tierWidth) {
		return false
	}
	if _, ok := imagevariant.FormatForExtension(ext); !ok {
		return false
	}
	original, info, _, err := h.findTierOriginal(path.Dir(urlPath), base, ext)
	if err != nil {
		return false
	}
	defer original.Close()
	if info.Size() <= 0 {
		return false
	}
	return tierSize >= info.Size()
}

// serveBytes 以字节形式应答（补派生结果）。
func (h *Handler) serveBytes(w http.ResponseWriter, r *http.Request, name string, data []byte, modTime time.Time) {
	header := w.Header()
	header.Set("Cache-Control", CacheControl)
	header.Set("ETag", contentETag(data))
	http.ServeContent(w, r, name, modTime, bytes.NewReader(data))
}

// cacheVariant 把补派生出的档位写回原图旁边（best effort）。
//
// 写失败不影响本次响应（内容已经在内存里）：uploads 目录只读时照样能返回 200，
// 只是每次都要重新派生。
func (h *Handler) cacheVariant(dir, name string, data []byte) {
	target, err := h.resolvePath(path.Join(dir, name))
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return
	}
	// 先写临时文件再 rename：并发请求不会读到半截文件。
	temp, err := os.CreateTemp(filepath.Dir(target), ".variant-*")
	if err != nil {
		return
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return
	}
	if err := os.Rename(tempName, target); err != nil {
		_ = os.Remove(tempName)
	}
}

// resolvePath 把 URL 路径解析成 uploads 目录内的磁盘路径，越界一律拒绝。
func (h *Handler) resolvePath(urlPath string) (string, error) {
	rootAbsolute, err := filepath.Abs(h.rootPath)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rootAbsolute, filepath.FromSlash(path.Clean("/"+urlPath)))
	if !strings.HasPrefix(target, rootAbsolute+string(os.PathSeparator)) {
		return "", fmt.Errorf("upload path escapes root: %q", urlPath)
	}
	return target, nil
}

// contentETag 用内容哈希做 ETag：补派生结果没有稳定的 mtime。
func contentETag(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf(`"%x"`, sum[:])
}

// etag 用 size + mtime 生成，替换图片后立刻失效。
func etag(info os.FileInfo) string {
	return fmt.Sprintf(`"%x-%x"`, info.ModTime().UnixNano(), info.Size())
}
