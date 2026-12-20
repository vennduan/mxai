package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/config"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestConfigureTrustedProxiesRejectsSpoofedForwardedIPFromUntrustedPeer(t *testing.T) {
	engine := gin.New()
	if err := configureTrustedProxies(engine, nil, zap.NewNop()); err != nil {
		t.Fatal(err)
	}
	engine.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	if resp.Body.String() != "203.0.113.9" {
		t.Fatalf("untrusted peer spoofed client IP: %q", resp.Body.String())
	}
}

func TestConfigureTrustedProxiesAcceptsForwardedIPFromConfiguredProxy(t *testing.T) {
	engine := gin.New()
	if err := configureTrustedProxies(engine, []string{"127.0.0.1/32"}, zap.NewNop()); err != nil {
		t.Fatal(err)
	}
	engine.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	if resp.Body.String() != "1.2.3.4" {
		t.Fatalf("trusted proxy client IP=%q, want 1.2.3.4", resp.Body.String())
	}
}

func TestConfigureTrustedProxiesRejectsInvalidCIDR(t *testing.T) {
	if err := configureTrustedProxies(gin.New(), []string{"not-a-cidr"}, zap.NewNop()); err == nil {
		t.Fatal("expected invalid trusted proxy configuration to fail")
	}
}

func TestConfigureTrustedProxiesRejectsTrustAllNetworks(t *testing.T) {
	for _, network := range []string{"0.0.0.0/0", "::/0"} {
		t.Run(network, func(t *testing.T) {
			if err := configureTrustedProxies(gin.New(), []string{network}, zap.NewNop()); err == nil {
				t.Fatalf("expected %s to be rejected", network)
			}
		})
	}
}

// TestTrustedProxiesStartupWarn 断言 trusted_proxies 为空或只含回环网段时启动打出 WARN，
// 配了非回环网段（172.18.0.0/16）时不打；两次运行共用同一份 config 结构，只替换
// trusted_proxies 这一个字段。
func TestTrustedProxiesStartupWarn(t *testing.T) {
	cases := []struct {
		name           string
		trustedProxies []string
		wantWarn       bool
	}{
		{name: "empty", trustedProxies: nil, wantWarn: true},
		{name: "loopback_cidr_only", trustedProxies: []string{"127.0.0.1/32", "::1/128"}, wantWarn: true},
		{name: "loopback_single_ip_only", trustedProxies: []string{"127.0.0.1", "::1"}, wantWarn: true},
		{name: "real_proxy_cidr", trustedProxies: []string{"172.18.0.0/16"}, wantWarn: false},
		{name: "loopback_plus_real_proxy", trustedProxies: []string{"127.0.0.1/32", "::1/128", "172.18.0.0/16"}, wantWarn: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.WarnLevel)
			baseCfg := config.Config{
				Server: config.ServerConfig{Mode: "release"},
			}
			// 两次运行共用同一份 config 结构，只替换 trusted_proxies 这一个字段。
			baseCfg.Server.TrustedProxies = tc.trustedProxies
			if err := configureTrustedProxies(gin.New(), baseCfg.Server.TrustedProxies, zap.New(core)); err != nil {
				t.Fatalf("configure trusted proxies: %v", err)
			}
			entries := logs.FilterMessage(trustedProxiesLoopbackOnlyWarnMsg).All()
			if !tc.wantWarn {
				if len(entries) != 0 {
					t.Fatalf("unexpected trusted_proxies WARN for %v: %+v", tc.trustedProxies, logs.All())
				}
				return
			}
			if len(entries) != 1 {
				t.Fatalf("want exactly 1 WARN for %v, got %d: %+v", tc.trustedProxies, len(entries), logs.All())
			}
			if entries[0].Level != zapcore.WarnLevel {
				t.Fatalf("want WARN level, got %s", entries[0].Level)
			}
			consequence, _ := entries[0].ContextMap()["consequence"].(string)
			for _, phrase := range []string{
				"按 IP 的身份识别将全部落在代理地址上",
				"按 IP 的限流会全站共用一个桶",
				"登录 5 次/300s",
			} {
				if !strings.Contains(consequence, phrase) {
					t.Fatalf("WARN consequence %q missing %q", consequence, phrase)
				}
			}
		})
	}
}
