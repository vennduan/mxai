package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// runReadinessRequest 用给定探活函数跑一次 /readyz，返回状态码与解析后的响应体。
func runReadinessRequest(t *testing.T, dbPing, redisPing pingFunc) (int, map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/readyz", newReadinessHandler(dbPing, redisPing))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	r.ServeHTTP(w, req)

	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal readiness body %q: %v", w.Body.String(), err)
	}
	return w.Code, body
}

func checksOf(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	checks, ok := body["checks"].(map[string]any)
	if !ok {
		t.Fatalf("body.checks missing or not an object: %v", body)
	}
	return checks
}

func TestReadinessAllDependenciesOK(t *testing.T) {
	code, body := runReadinessRequest(t,
		func(ctx context.Context) error { return nil },
		func(ctx context.Context) error { return nil },
	)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if body["status"] != "ok" {
		t.Fatalf("body.status = %v, want ok", body["status"])
	}
	checks := checksOf(t, body)
	if checks["database"] != "ok" || checks["redis"] != "ok" {
		t.Fatalf("checks = %v, want database=ok redis=ok", checks)
	}
}

func TestReadinessRedisDisabledIsStillReady(t *testing.T) {
	// Redis 未启用（redisPing == nil）不算失败，只标注 disabled。
	code, body := runReadinessRequest(t,
		func(ctx context.Context) error { return nil },
		nil,
	)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	checks := checksOf(t, body)
	if checks["redis"] != "disabled" {
		t.Fatalf("checks.redis = %v, want disabled", checks["redis"])
	}
}

func TestReadinessDatabaseErrorReturns503(t *testing.T) {
	code, body := runReadinessRequest(t,
		func(ctx context.Context) error { return errors.New("db down") },
		func(ctx context.Context) error { return nil },
	)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
	if body["status"] != "degraded" {
		t.Fatalf("body.status = %v, want degraded", body["status"])
	}
	checks := checksOf(t, body)
	if checks["database"] != "error" {
		t.Fatalf("checks.database = %v, want error", checks["database"])
	}
}

func TestReadinessDatabaseUnconfiguredReturns503(t *testing.T) {
	// dbPing == nil 表示数据库未接入：本应用离不开数据库，应判未就绪。
	code, body := runReadinessRequest(t, nil, nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
	checks := checksOf(t, body)
	if checks["database"] != "unconfigured" {
		t.Fatalf("checks.database = %v, want unconfigured", checks["database"])
	}
}

func TestReadinessRedisErrorReturns503(t *testing.T) {
	code, body := runReadinessRequest(t,
		func(ctx context.Context) error { return nil },
		func(ctx context.Context) error { return errors.New("redis down") },
	)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", code)
	}
	checks := checksOf(t, body)
	if checks["redis"] != "error" {
		t.Fatalf("checks.redis = %v, want error", checks["redis"])
	}
}
