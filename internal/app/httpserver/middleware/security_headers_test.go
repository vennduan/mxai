package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// longSource is a 257-char source token that exceeds maxFrameAncestorTokenLength.
func longSource() string {
	s := "http://partner.example.com"
	for len(s) < maxFrameAncestorTokenLength+1 {
		s += "x"
	}
	return s
}

func TestBuildFrameAncestors(t *testing.T) {
	noneToken := "'none'"
	cases := []struct {
		name            string
		redactExtra     []string
		allowTelegram   bool
		want            string
	}{
		{
			name:          "config untouched => only built-in self",
			redactExtra:   nil,
			allowTelegram: false,
			want:          "'self'",
		},
		{
			name:          "extra sources appended, built-in self kept",
			redactExtra:   []string{"http://partner.example.com", "https://pwa.example.com"},
			allowTelegram: false,
			want:          "'self' http://partner.example.com https://pwa.example.com",
		},
		{
			name:          "telegram mini app source when declared",
			redactExtra:   []string{"http://partner.example.com"},
			allowTelegram: true,
			want:          "'self' http://partner.example.com https://web.telegram.org",
		},
		{
			name:          "telegram mini app source when no extra",
			redactExtra:   nil,
			allowTelegram: true,
			want:          "'self' https://web.telegram.org",
		},
		{
			name:          "duplicate extra sources deduped",
			redactExtra:   []string{"http://partner.example.com", "http://partner.example.com"},
			allowTelegram: false,
			want:          "'self' http://partner.example.com",
		},
		{
			name:          "'none' wins over extra and telegram",
			redactExtra:   []string{"http://partner.example.com", noneToken},
			allowTelegram: true,
			want:          noneToken,
		},
		{
			name:          "'none' alone, whitespace stripped",
			redactExtra:   []string{"  'none'  "},
			allowTelegram: false,
			want:          noneToken,
		},
		{
			name:          "control characters and NUL tokens are dropped",
			redactExtra:   []string{"http://evil.com\x00", "http://a.com\r\nhttp://b.com"},
			allowTelegram: false,
			want:          "'self'",
		},
		{
			name:          "blank and too-long tokens are dropped",
			redactExtra:   []string{"", longSource()},
			allowTelegram: false,
			want:          "'self'",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildFrameAncestors(tc.redactExtra, tc.allowTelegram)
			if got != tc.want {
				t.Fatalf("BuildFrameAncestors(%v, %v) = %q, want %q", tc.redactExtra, tc.allowTelegram, got, tc.want)
			}
		})
	}
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newApp := func(fields ...string) *gin.Engine {
		t.Helper()
		r := gin.New()
		r.Use(RecoveryMiddleware())
		r.Use(SecurityHeadersMiddleware(BuildFrameAncestors(fields, false)))
		return r
	}

	run := func(app *gin.Engine, w *httptest.ResponseRecorder, req *http.Request) {
		app.ServeHTTP(w, req)
	}

	t.Run("normal response carries all three headers", func(t *testing.T) {
		app := newApp("http://partner.example.com")
		app.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options %q, want nosniff", got)
		}
		if got := w.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
			t.Errorf("Referrer-Policy %q, want strict-origin-when-cross-origin", got)
		}
		if want := "frame-ancestors 'self' http://partner.example.com"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", w.Header().Get("Content-Security-Policy"), want)
		}
		if w.Code != http.StatusOK {
			t.Errorf("status %d, want 200", w.Code)
		}
	})

	t.Run("headers survive OPTIONS preflight abort", func(t *testing.T) {
		app := newApp()
		app.OPTIONS("/ping", func(c *gin.Context) { c.AbortWithStatus(http.StatusNoContent) })

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodOptions, "/ping", nil))
		if want := "frame-ancestors 'self'"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", w.Header().Get("Content-Security-Policy"), want)
		}
	})

	t.Run("headers survive early abort (401/429/400)", func(t *testing.T) {
		app := newApp()
		app.GET("/ping", func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if want := "frame-ancestors 'self'"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", w.Header().Get("Content-Security-Policy"), want)
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options %q, want nosniff", got)
		}
	})

	t.Run("headers survive panic (500)", func(t *testing.T) {
		app := newApp()
		app.GET("/ping", func(c *gin.Context) { panic("boom") })

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if want := "frame-ancestors 'self'"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", w.Header().Get("Content-Security-Policy"), want)
		}
		if w.Code != http.StatusInternalServerError {
			t.Errorf("status %d, want 500", w.Code)
		}
	})

	t.Run("headers survive 404 (not found)", func(t *testing.T) {
		app := newApp("http://partner.example.com")
		app.GET("/ping", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodGet, "/not-here", nil))
		if want := "frame-ancestors 'self' http://partner.example.com"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", w.Header().Get("Content-Security-Policy"), want)
		}
	})

	t.Run("downstream sets the same header last", func(t *testing.T) {
		app := newApp()
		app.GET("/ping", func(c *gin.Context) {
			c.Header("Content-Security-Policy", "frame-ancestors 'none'")
			c.String(http.StatusOK, "ok")
		})

		w := httptest.NewRecorder()
		run(app, w, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if want := "frame-ancestors 'none'"; w.Header().Get("Content-Security-Policy") != want {
			t.Errorf("CSP %q, want %q", want, w.Header().Get("Content-Security-Policy"))
		}
	})
}
