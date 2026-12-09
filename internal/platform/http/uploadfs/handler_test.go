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
	if err := os.WriteFile(filepath.Join(root, "common", "icon.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatalf("write svg: %v", err)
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

func TestSVGForcedDownload(t *testing.T) {
	recorder := request(t, newTestHandler(t), http.MethodGet, "/common/icon.svg", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Disposition"); got != "attachment" {
		t.Fatalf("Content-Disposition = %q, want attachment", got)
	}
}

func TestHeadAndConditionalRequest(t *testing.T) {
	h := newTestHandler(t)

	head := request(t, h, http.MethodHead, "/common/asset.png", nil)
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD status = %d body = %q", head.Code, head.Body.String())
	}
	if head.Header().Get("Cache-Control") != CacheControl {
		t.Fatalf("HEAD Cache-Control = %q", head.Header().Get("Cache-Control"))
	}

	notModified := request(t, h, http.MethodGet, "/common/asset.png", http.Header{"If-None-Match": {head.Header().Get("ETag")}})
	if notModified.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want 304", notModified.Code)
	}
	if notModified.Header().Get("Cache-Control") != CacheControl {
		t.Fatalf("304 Cache-Control = %q", notModified.Header().Get("Cache-Control"))
	}
}

func TestRangedRequestKeepsCacheControl(t *testing.T) {
	recorder := request(t, newTestHandler(t), http.MethodGet, "/common/asset.png", http.Header{"Range": {"bytes=0-2"}})
	if recorder.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want 206", recorder.Code)
	}
	if recorder.Header().Get("Cache-Control") != CacheControl {
		t.Fatalf("206 Cache-Control = %q", recorder.Header().Get("Cache-Control"))
	}
}
