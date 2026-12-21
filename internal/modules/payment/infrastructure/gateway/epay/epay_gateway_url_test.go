package epay

import (
	"errors"
	"strings"
	"testing"
)

// newGatewayURLTestConfig 造一份除 gateway_url 外都合法的 v1 配置。
func newGatewayURLTestConfig(gatewayURL string) *Config {
	return &Config{
		GatewayURL:  gatewayURL,
		EpayVersion: VersionV1,
		MerchantID:  "1001",
		MerchantKey: "key-001",
		NotifyURL:   "https://api.example.com/api/v1/payments/callback",
		ReturnURL:   "https://shop.example.com/pay",
	}
}

// TestValidateConfigAcceptsGatewayURLRootAddress 合法形态：站点根地址（含端口、含纯目录子路径）。
func TestValidateConfigAcceptsGatewayURLRootAddress(t *testing.T) {
	valid := []string{
		"https://pay.example.com",
		"https://pay.example.com/",
		"https://host:8080",
		"https://host/epay/",
		"https://host/a.b/c", // 末段无点即通过：判据只看末段，不看整条 path 有无点
		"https://host",       // path 为空 ⇒ 末段是空串，通过
		"https://host/",      // path 只有 "/" ⇒ 末段是空串，通过
	}
	for _, gatewayURL := range valid {
		cfg := newGatewayURLTestConfig(gatewayURL)
		if err := ValidateConfig(cfg); err != nil {
			t.Fatalf("ValidateConfig(%q) should accept valid gateway_url, got error: %v", gatewayURL, err)
		}
	}
}

// TestValidateConfigRejectsGatewayURLFilePath 非法形态：误填了接口文件路径 / 非 http(s) / 无 host。
//
// 报错文案必须让管理员看懂「这里要填站点根地址，不要带文件路径」，因此断言具体片段，
// 而不是只断言 error != nil。
func TestValidateConfigRejectsGatewayURLFilePath(t *testing.T) {
	invalid := []struct {
		name        string
		gatewayURL  string
		wantContain []string
	}{
		{
			name:        "submit.php",
			gatewayURL:  "https://host/submit.php",
			wantContain: []string{"site root address", "file path", "submit.php"},
		},
		{
			name:        "mapi.php",
			gatewayURL:  "https://host/mapi.php",
			wantContain: []string{"site root address", "file path", "mapi.php"},
		},
		{
			name:        "nested index.php",
			gatewayURL:  "https://host/path/index.php",
			wantContain: []string{"site root address", "file path", "index.php"},
		},
		{
			// 判据是「末段含点」而非 .php 后缀名单：换成别的扩展名同样必须被拒。
			name:        "non-php extension",
			gatewayURL:  "https://host/gateway.asp",
			wantContain: []string{"site root address", "file path", "gateway.asp"},
		},
		{
			// 已定稿的取舍：带点的目录名（如 /api/v2.1/）一并拒掉，宁可漏放目录形态。
			name:        "dotted directory segment",
			gatewayURL:  "https://host/api/v2.1/",
			wantContain: []string{"site root address", "file path", "v2.1"},
		},
		{
			name:        "no host",
			gatewayURL:  "http://",
			wantContain: []string{"site root address", "file path", "host"},
		},
		{
			name:        "non http scheme",
			gatewayURL:  "ftp://host/x",
			wantContain: []string{"site root address", "file path", "http"},
		},
		{
			name:        "empty",
			gatewayURL:  "",
			wantContain: []string{"site root address", "file path"},
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			cfg := newGatewayURLTestConfig(tc.gatewayURL)
			err := ValidateConfig(cfg)
			if err == nil {
				t.Fatalf("ValidateConfig(%q) should reject invalid gateway_url, got nil error", tc.gatewayURL)
			}
			if !errors.Is(err, ErrConfigInvalid) {
				t.Fatalf("ValidateConfig(%q) error should wrap ErrConfigInvalid, got: %v", tc.gatewayURL, err)
			}
			for _, want := range tc.wantContain {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("ValidateConfig(%q) error message should mention %q, got: %v", tc.gatewayURL, want, err)
				}
			}
		})
	}
}

// TestBuildEndpointNoDuplicatePath 端点拼接回归：合法根地址拼出来的 endpoint
// 不含重复斜杠、不含 .php.php 之类被追加两遍的文件名。
func TestBuildEndpointNoDuplicatePath(t *testing.T) {
	cases := []struct {
		gatewayURL string
		apiPath    string
		want       string
	}{
		{"https://pay.example.com", "/submit.php", "https://pay.example.com/submit.php"},
		{"https://pay.example.com/", "/submit.php", "https://pay.example.com/submit.php"},
		{"https://host:8080", "/mapi.php", "https://host:8080/mapi.php"},
		{"https://host/epay/", "/api/pay/create", "https://host/epay/api/pay/create"},
		{"https://pay.example.com", "/api/pay/submit", "https://pay.example.com/api/pay/submit"},
	}
	for _, tc := range cases {
		got := buildEndpoint(tc.gatewayURL, tc.apiPath)
		if got != tc.want {
			t.Fatalf("buildEndpoint(%q, %q) = %q, want %q", tc.gatewayURL, tc.apiPath, got, tc.want)
		}
		if strings.Contains(got, ".php.php") {
			t.Fatalf("buildEndpoint(%q, %q) = %q, must not contain duplicated .php file name", tc.gatewayURL, tc.apiPath, got)
		}
		rest := got
		if idx := strings.Index(rest, "://"); idx >= 0 {
			rest = rest[idx+3:]
		}
		if strings.Contains(rest, "//") {
			t.Fatalf("buildEndpoint(%q, %q) = %q, must not contain duplicated slash in path", tc.gatewayURL, tc.apiPath, got)
		}
	}
}
