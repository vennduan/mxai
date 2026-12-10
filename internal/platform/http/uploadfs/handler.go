// Package uploadfs 服务 /uploads 下的本地上传文件。
//
// 不能只用 Group 中间件挂 http.FileServer：中间件无法区分响应状态，
// 404 也会带上缓存头，客户端和中间缓存会把「暂时不存在的图片」缓存很久。
// 这里先确认文件存在且是普通文件，命中后才设置缓存头，404 完全不设。
package uploadfs

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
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
	if contentType, inline := inlineExtensions[strings.ToLower(path.Ext(r.URL.Path))]; inline {
		// 显式设置，避免 http.ServeContent 按运行时 mime 表再推断一次：
		// 那份表随 Go 版本变化，会让 .webm 之类的取值在不同版本下不一致。
		header.Set("Content-Type", contentType)
	} else {
		// 认不出的格式一律不给浏览器渲染机会，这是有意设计（不是漏判）。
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
