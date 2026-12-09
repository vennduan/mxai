// Package uploadfs 服务 /uploads 下的本地上传文件。
//
// 不能只用 Group 中间件挂 http.FileServer：中间件无法区分响应状态，
// 404 也会带上缓存头，客户端和中间缓存会把「暂时不存在的图片」缓存很久。
// 这里先确认文件存在且是普通文件，命中后才设置缓存头，404 完全不设。
package uploadfs

import (
	"fmt"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
)

// CacheControl 只用于成功响应（200/206/304）。
// 上传内容可变（用户换图要立刻生效），因此不加 immutable，仅 7 天缓存 + 过期后后台校验。
const CacheControl = "public, max-age=604800, stale-while-revalidate=86400"

// inlineTypes 是可以内联显示的内容类型白名单，其余一律强制下载。
//
// 不能反向列黑名单：http.ServeContent 认得的扩展名远多于能列全的
// （.mht/.xht/.shtml/.hta/...），漏一个就多一条执行路径。
// image/svg+xml 故意不在白名单里——SVG 能内嵌脚本，必须下载。
// 未知扩展名经 mime.TypeByExtension 返回空串，不在白名单 ⇒ 同样强制下载。
var inlineTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
	"image/avif": true,
	"video/mp4":  true,
	"video/webm": true,
}

// Handler 是按状态区分缓存的静态文件处理器。
type Handler struct {
	root http.Dir
}

// New 返回服务 root 目录的 Handler。
func New(root string) *Handler {
	return &Handler{root: http.Dir(root)}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 安全头与状态无关：404 也照样带上，避免上传内容在站点源下执行脚本。
	header := w.Header()
	header.Set("Content-Security-Policy", "sandbox; script-src 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	if !inlineTypes[contentTypeOf(r.URL.Path)] {
		// 未知扩展名经 mime.TypeByExtension 得到空串，不在白名单 ⇒ 走下载。
		// 这是有意设计（不是漏判）：认不出的格式一律不给浏览器渲染机会。
		header.Set("Content-Disposition", "attachment")
	}

	file, err := h.root.Open(r.URL.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	header.Set("Cache-Control", CacheControl)
	header.Set("ETag", etag(info))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

// etag 用 size + mtime 生成，替换图片后立刻失效。
func etag(info os.FileInfo) string {
	return fmt.Sprintf(`"%x-%x"`, info.ModTime().UnixNano(), info.Size())
}

// contentTypeOf 按扩展名推断内容类型；mime.TypeByExtension 可能带 "; charset=utf-8"。
func contentTypeOf(name string) string {
	contentType := mime.TypeByExtension(strings.ToLower(path.Ext(name)))
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = contentType[:idx]
	}
	return contentType
}
