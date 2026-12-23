package publicconfighttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/dujiao-next/internal/constants"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingscontract "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type googleAuthPublicStub map[string]interface{}

func (s googleAuthPublicStub) PublicConfig() map[string]interface{} {
	return map[string]interface{}(s)
}

func TestResolveGoogleAuthPublicConfig(t *testing.T) {
	tests := []struct {
		name     string
		source   GoogleAuthPublic
		fallback GoogleAuthFallback
		want     map[string]interface{}
	}{
		{
			name:     "fallback enabled",
			fallback: GoogleAuthFallback{Enabled: true, ClientID: " fallback-client "},
			want:     map[string]interface{}{"enabled": true, "client_id": "fallback-client"},
		},
		{
			name:     "service overrides fallback",
			source:   googleAuthPublicStub{"enabled": true, "client_id": " runtime-client ", "unexpected": "private"},
			fallback: GoogleAuthFallback{Enabled: false, ClientID: "fallback-client"},
			want:     map[string]interface{}{"enabled": true, "client_id": "runtime-client"},
		},
		{
			name:     "missing client id fails closed",
			source:   googleAuthPublicStub{"enabled": true, "client_id": ""},
			fallback: GoogleAuthFallback{Enabled: true, ClientID: "fallback-client"},
			want:     map[string]interface{}{"enabled": false, "client_id": ""},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveGoogleAuthPublicConfig(test.source, test.fallback); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("public config = %#v, want %#v", got, test.want)
			}
		})
	}
}

// item 858：公开配置里的 contact 兜底曾是上游出厂默认值
// （https://telegram.me/dujiaoka 与 https://wa.me/1234567890）。
// 站点没配 site_config 时这两个值会直接对外展示，等于挂着别人的联系方式。
// 这里钉死两条行为：
//  1. 未配置 site_config ⇒ contact.telegram / contact.whatsapp 为空；
//  2. 配置了 site_config.contact ⇒ 原样返回主人配的值（覆盖仍然生效）。

type publicConfigStoreStub struct {
	values map[string]jsonmap.JSON
}

func (s *publicConfigStoreStub) GetByKey(key string) (jsonmap.JSON, bool, error) {
	value, ok := s.values[key]
	return value, ok, nil
}

func (s *publicConfigStoreStub) Upsert(key string, value jsonmap.JSON) (jsonmap.JSON, error) {
	if s.values == nil {
		s.values = map[string]jsonmap.JSON{}
	}
	s.values[key] = value
	return value, nil
}

type publicConfigCacheStub struct{}

func (publicConfigCacheStub) CacheKey(*uint) string { return "public-config-test" }

func (publicConfigCacheStub) GetJSON(_ context.Context, _ string, _ *map[string]interface{}) (bool, error) {
	return false, nil
}

func (publicConfigCacheStub) SetJSON(_ context.Context, _ string, _ interface{}, _ time.Duration) error {
	return nil
}

type publicConfigPaymentStub struct{}

func (publicConfigPaymentStub) GetOrderPaymentChannels() ([]map[string]interface{}, error) {
	return []map[string]interface{}{}, nil
}

// publicConfigSettingsStub 只把 GetConfig 接到真实的 settings 服务上（合并逻辑是生产逻辑），
// 其余方法与本用例无关，返回零值即可。
type publicConfigSettingsStub struct {
	svc *settingsapp.Service
}

func (s publicConfigSettingsStub) GetConfig(defaults map[string]interface{}) (map[string]interface{}, error) {
	return s.svc.GetConfig(defaults)
}

func (publicConfigSettingsStub) GetWalletRechargeChannelIDs() []uint { return nil }

func (publicConfigSettingsStub) GetWalletOnlyPayment() bool { return false }

func (publicConfigSettingsStub) GetAffiliateSettingMap() (map[string]interface{}, error) {
	return map[string]interface{}{}, nil
}

func (publicConfigSettingsStub) GetSMTPEnabled() bool { return false }

func (publicConfigSettingsStub) GetRegistrationEnabled(defaultValue bool) (bool, error) {
	return defaultValue, nil
}

func (publicConfigSettingsStub) GetEmailVerificationEnabled(defaultValue bool) (bool, error) {
	return defaultValue, nil
}

func (publicConfigSettingsStub) GetRegistrationInviteOnly() (bool, error) { return false, nil }

func (publicConfigSettingsStub) GetRegistrationEmailDomainPolicy() (bool, []string, error) {
	return false, nil, nil
}

func (s publicConfigSettingsStub) GetByKey(key string) (interface{}, error) {
	value, err := s.svc.GetByKey(key)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, nil
	}
	return value, nil
}

func (publicConfigSettingsStub) GetActiveHomeAnnouncement() (jsonmap.JSON, bool) { return nil, false }

func fetchPublicConfig(t *testing.T, store settingscontract.Store) map[string]interface{} {
	t.Helper()
	gin.SetMode(gin.TestMode)

	handler := NewHandler(
		publicConfigCacheStub{},
		publicConfigSettingsStub{svc: settingsapp.NewService(store)},
		publicConfigPaymentStub{},
		nil,
		nil,
		TelegramAuthFallback{},
		nil,
		GoogleAuthFallback{},
		nil,
	)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)

	handler.GetConfig(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected http status %d, body=%s", recorder.Code, recorder.Body.String())
	}

	var envelope struct {
		StatusCode int                    `json:"status_code"`
		Data       map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	if envelope.StatusCode != 0 {
		t.Fatalf("unexpected status_code %d, body=%s", envelope.StatusCode, recorder.Body.String())
	}
	return envelope.Data
}

func contactValues(t *testing.T, data map[string]interface{}) (string, string) {
	t.Helper()
	contact, ok := data["contact"].(map[string]interface{})
	if !ok {
		t.Fatalf("contact missing in public config: %v", data)
	}
	telegram, _ := contact["telegram"].(string)
	whatsapp, _ := contact["whatsapp"].(string)
	return telegram, whatsapp
}

// 未配置 site_config 时，contact 兜底必须为空，不能再出现上游出厂的演示值。
func TestPublicConfigWithoutSiteConfigHasNoDemoContact(t *testing.T) {
	store := &publicConfigStoreStub{}
	data := fetchPublicConfig(t, store)

	telegram, whatsapp := contactValues(t, data)
	if telegram != "" || whatsapp != "" {
		t.Fatalf("unconfigured contact must be empty, got telegram=%q whatsapp=%q", telegram, whatsapp)
	}
	for _, demo := range []string{"dujiaoka", "1234567890", "telegram.me/dujiaoka", "wa.me/1234567890"} {
		if telegram == demo || whatsapp == demo {
			t.Fatalf("demo contact value must not be exposed: telegram=%q whatsapp=%q", telegram, whatsapp)
		}
	}
}

// 出厂兜底常量本身也不允许再带演示值。
func TestDefaultPublicConfigContactIsEmpty(t *testing.T) {
	contact, ok := defaultPublicConfig()["contact"].(map[string]interface{})
	if !ok {
		t.Fatalf("default contact missing")
	}
	if contact["telegram"] != "" || contact["whatsapp"] != "" {
		t.Fatalf("default contact must be empty, got %v", contact)
	}
}

// 反转验证：站点配置了 contact 时，仍原样返回主人配的值（覆盖逻辑不受清理改动影响）。
func TestPublicConfigKeepsConfiguredContact(t *testing.T) {
	store := &publicConfigStoreStub{values: map[string]jsonmap.JSON{
		constants.SettingKeySiteConfig: {
			"contact": map[string]interface{}{
				"telegram": "https://t.me/mxai-owner",
				"whatsapp": "https://wa.me/15551234567",
			},
		},
	}}

	data := fetchPublicConfig(t, store)
	telegram, whatsapp := contactValues(t, data)
	if telegram != "https://t.me/mxai-owner" {
		t.Fatalf("configured telegram must be returned as-is, got %q", telegram)
	}
	if whatsapp != "https://wa.me/15551234567" {
		t.Fatalf("configured whatsapp must be returned as-is, got %q", whatsapp)
	}
}
