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
	if strings.EqualFold(path.Ext(r.URL.Path), ".svg") {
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
