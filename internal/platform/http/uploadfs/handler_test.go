package uploadfs

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "common"), 0o755); err != nil {
		t.Fatalf("create uploads dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "common", "asset.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatalf("write asset: %v", err)
	}
	for name, body := range map[string]string{
		"icon.svg":   "<svg/>",
		"page.html":  "<html></html>",
		"doc.xml":    "<x/>",
		"page.shtml": "<html></html>",
		"no-ext":     "plain",
		"icon.webp":  "webp-bytes",
		"icon.avif":  "avif-bytes",
		"clip.mp4":   "mp4-bytes",
		"clip.webm":  "webm-bytes",
	} {
		if err := os.WriteFile(filepath.Join(root, "common", name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return New(root)
}

func request(t *testing.T, h http.Handler, method, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for key, values := range header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)
	return recorder
}

func TestSuccessSetsSingleCacheControlWithValidators(t *testing.T) {
	recorder := request(t, newTestHandler(t), http.MethodGet, "/common/asset.png", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Values("Cache-Control"); len(got) != 1 || got[0] != CacheControl {
		t.Fatalf("Cache-Control = %v, want exactly [%q]", got, CacheControl)
	}
	if got := recorder.Header().Get("Cache-Control"); len(got) >= len("immutable") && got[len(got)-len("immutable"):] == "immutable" {
		t.Fatal("Cache-Control must not be immutable: uploaded files can be replaced")
	}
	if recorder.Header().Get("ETag") == "" {
		t.Fatal("ETag must be set so replaced files invalidate")
	}
	if recorder.Header().Get("Last-Modified") == "" {
		t.Fatal("Last-Modified must be set")
	}
}

func TestMissingFileOmitsCacheHeaders(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{
		"/nope-xyz.png",
		"/common", // 目录不列目录
		"/nope/missing.png",
		"/../handler.go", // 越权路径
	} {
		t.Run(target, func(t *testing.T) {
			recorder := request(t, h, http.MethodGet, target, nil)
			if recorder.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", recorder.Code)
			}
			if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
				t.Fatalf("404 must not set Cache-Control, got %v", got)
			}
			if recorder.Header().Get("ETag") != "" || recorder.Header().Get("Last-Modified") != "" {
				t.Fatal("404 must not carry validators")
			}
		})
	}
}

func TestSecurityHeadersOnEveryStatus(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{"/common/asset.png", "/nope-xyz.png"} {
		t.Run(target, func(t *testing.T) {
			recorder := request(t, h, http.MethodGet, target, nil)
			if got := recorder.Header().Get("Content-Security-Policy"); got != "sandbox; script-src 'none'" {
				t.Errorf("Content-Security-Policy = %q", got)
			}
			if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q", got)
			}
		})
	}
}

// 白名单之外一律强制下载：scene=telegram 上传不校验扩展名与 MIME，
// .html/.xml 等可落到可公开访问的目录，黑名单列不全，只能白名单。
func TestNonWhitelistedFormatsForcedDownload(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{
		"/common/icon.svg",
		"/common/page.html",
		"/common/doc.xml",
		"/common/page.shtml",
		"/common/no-ext",
	} {
		t.Run(target, func(t *testing.T) {
			recorder := request(t, h, http.MethodGet, target, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			if got := recorder.Header().Get("Content-Disposition"); got != "attachment" {
				t.Fatalf("Content-Disposition = %q, want attachment", got)
			}
		})
	}
}

func TestWhitelistedTypesStayInline(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{
		"/common/asset.png",
		"/common/icon.webp",
		"/common/icon.avif",
		"/common/clip.mp4",
		"/common/clip.webm",
	} {
		t.Run(target, func(t *testing.T) {
			recorder := request(t, h, http.MethodGet, target, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", recorder.Code)
			}
			if got := recorder.Header().Get("Content-Disposition"); got != "" {
				t.Fatalf("Content-Disposition = %q, want empty (inline)", got)
			}
		})
	}
}

// Content-Type 必须由 code 里的扩展名表决定，不能依赖运行时 mime 表：
// Go 1.26 把 .webm 认成 audio/webm，1.27 才改成 video/webm 并把 audio 还给 .weba。
// 只断言 Content-Disposition 是 inline 的话，把 audio/webm 塞进白名单这种「假修」
// 也会通过（浏览器拿到 audio/webm 仍然不能内联播视频），所以这里把取值也锁住。
func TestWebmContentTypeStable(t *testing.T) {
	recorder := request(t, newTestHandler(t), http.MethodGet, "/common/clip.webm", nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Disposition"); got != "" {
		t.Fatalf("Content-Disposition = %q, want empty (inline)", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "video/webm" {
		t.Fatalf("Content-Type = %q, want video/webm (must not follow runtime mime table)", got)
	}
}

// http.Dir.Open 会拒绝 ..；这条测试是为了将来换 file server 时不会悄悄放开。
// 三种编码都测：不同 server 的解码时机不同，测的是最终行为，不是解码顺序。
// 注意：Content-Disposition 与其它安全头一样无条件设置，404 也带，这里只断言零缓存头。
func TestPathTraversalRejected(t *testing.T) {
	h := newTestHandler(t)
	for _, target := range []string{
		"/../../etc/passwd",
		"/../handler.go",
		"/..%2f..%2fetc%2fpasswd",
		"/%2e%2e/%2e%2e/etc/passwd",
		"/%2e%2e%2f%2e%2e%2fetc%2fpasswd",
		// 双重编码：验证「只解码一次」这个假设，结论要写进 PR（过 = 确认假设，不过 = 二次解码的新问题）。
		"/%252e%252e%252f%252e%252e%252fetc%252fpasswd",
	} {
		t.Run(target, func(t *testing.T) {
			recorder := request(t, h, http.MethodGet, target, nil)
			t.Logf("%s -> %d Cache-Control=%v", target, recorder.Code, recorder.Header().Values("Cache-Control"))
			if recorder.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", recorder.Code)
			}
			if got := recorder.Header().Values("Cache-Control"); len(got) != 0 {
				t.Fatalf("404 must not set Cache-Control, got %v", got)
			}
			if got := recorder.Header().Values("ETag"); len(got) != 0 {
				t.Fatalf("404 must not set ETag, got %v", got)
			}
		})
	}
}
