package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type stub2FARequirement bool

func (s stub2FARequirement) IsAdmin2FARequired() bool { return bool(s) }

func setupAdmin2FAMiddleware(t *testing.T, required bool) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if c.GetHeader("X-Test-Super") == "1" {
			c.Set(adminIsSuperContextKey, true)
		}
		if c.GetHeader("X-Test-Totp") == "1" {
			c.Set(adminTotpEnabledContextKey, true)
		}
		c.Next()
	})
	g := r.Group("", RequireSuperAdmin2FA(stub2FARequirement(required)))
	g.GET("/admin/products", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	g.GET("/admin/2fa/status", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	g.POST("/admin/2fa/setup", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	g.POST("/admin/2fa/enable", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	g.GET("/admin/authz/me", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	return r
}

func perform2FARequest(r *gin.Engine, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decode2FAResponse(t *testing.T, w *httptest.ResponseRecorder) response.Response {
	t.Helper()
	var payload response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v (%s)", err, w.Body.String())
	}
	return payload
}

func TestRequireSuperAdmin2FA_BlocksUnboundSuperWhenRequired(t *testing.T) {
	r := setupAdmin2FAMiddleware(t, true)
	w := perform2FARequest(r, http.MethodGet, "/admin/products", map[string]string{"X-Test-Super": "1"})
	if w.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d", w.Code)
	}
	payload := decode2FAResponse(t, w)
	if payload.StatusCode != response.CodeForbidden {
		t.Fatalf("business code want %d got %d", response.CodeForbidden, payload.StatusCode)
	}
	data, ok := payload.Data.(map[string]interface{})
	if !ok || data["code"] != admin2FABindingRequiredCode {
		t.Fatalf("expected binding-required marker, got %#v", payload.Data)
	}
}

func TestRequireSuperAdmin2FA_AllowsBoundSuper(t *testing.T) {
	r := setupAdmin2FAMiddleware(t, true)
	w := perform2FARequest(r, http.MethodGet, "/admin/products", map[string]string{
		"X-Test-Super": "1",
		"X-Test-Totp":  "1",
	})
	if payload := decode2FAResponse(t, w); payload.StatusCode != response.CodeOK {
		t.Fatalf("bound super must pass, got code %d", payload.StatusCode)
	}
}

func TestRequireSuperAdmin2FA_AllowsUnboundSuperWhenPolicyOff(t *testing.T) {
	r := setupAdmin2FAMiddleware(t, false)
	w := perform2FARequest(r, http.MethodGet, "/admin/products", map[string]string{"X-Test-Super": "1"})
	if payload := decode2FAResponse(t, w); payload.StatusCode != response.CodeOK {
		t.Fatalf("policy off must allow unbound super, got code %d", payload.StatusCode)
	}
}

func TestRequireSuperAdmin2FA_IgnoresNonSuperAdmins(t *testing.T) {
	r := setupAdmin2FAMiddleware(t, true)
	w := perform2FARequest(r, http.MethodGet, "/admin/products", nil)
	if payload := decode2FAResponse(t, w); payload.StatusCode != response.CodeOK {
		t.Fatalf("non-super admin must be unaffected, got code %d", payload.StatusCode)
	}
}

func TestRequireSuperAdmin2FA_AllowlistsBindingEndpoints(t *testing.T) {
	r := setupAdmin2FAMiddleware(t, true)
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/admin/2fa/status"},
		{http.MethodPost, "/admin/2fa/setup"},
		{http.MethodPost, "/admin/2fa/enable"},
		{http.MethodGet, "/admin/authz/me"},
	}
	for _, tc := range cases {
		w := perform2FARequest(r, tc.method, tc.path, map[string]string{"X-Test-Super": "1"})
		if payload := decode2FAResponse(t, w); payload.StatusCode != response.CodeOK {
			t.Errorf("%s %s must stay reachable for binding, got code %d", tc.method, tc.path, payload.StatusCode)
		}
	}
}
