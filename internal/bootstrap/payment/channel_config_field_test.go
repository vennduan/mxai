package paymentbootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	paymentapp "github.com/dujiao-next/internal/modules/payment/application"
	epayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/epay"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	paymenttransport "github.com/dujiao-next/internal/modules/payment/transport/http"

	"github.com/dujiao-next/internal/constants"

	"github.com/gin-gonic/gin"
)

// TestAdminCreatePaymentChannelMissingCallbackReturnsFieldName 端到端：
// 新建 epay 渠道缺回调地址时，后台接口必须回显缺的是哪个字段
// （消息带字段名 + data.field），而不是笼统的「支付渠道配置不完整」。
//
// 这条用例走的是真实链路：epay adapter → PaymentService.ValidateChannel
// → mapTransportError → 后台 HTTP handler，中间没有任何替身。
func TestAdminCreatePaymentChannelMissingCallbackReturnsFieldName(t *testing.T) {
	gin.SetMode(gin.TestMode)

	reg := provider.NewRegistry()
	reg.Register(constants.PaymentProviderEpay, "", epayadapter.NewEpayAdapter())
	svc := paymentapp.NewPaymentService(paymentapp.PaymentServiceOptions{PaymentProviderRegistry: reg})

	handler := paymenttransport.NewAdminChannelHandler(adminChannelCatalogAdapter{payments: svc})

	body := `{"name":"epay","provider_type":"epay","channel_type":"alipay","interaction_mode":"qr",` +
		`"config_json":{"epay_version":"v1","gateway_url":"https://pay.example.com","merchant_id":"10001",` +
		`"merchant_key":"merchant-secret","return_url":"https://example.com/pay"}}`

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/payment-channels", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	handler.CreatePaymentChannel(c)

	t.Logf("response body: %s", recorder.Body.String())

	var payload struct {
		StatusCode int    `json:"status_code"`
		Msg        string `json:"msg"`
		Data       struct {
			Field string `json:"field"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response body failed: %v", err)
	}
	if payload.StatusCode != 400 {
		t.Fatalf("status_code = %d, want 400", payload.StatusCode)
	}
	if !strings.Contains(payload.Msg, "notify_url") {
		t.Fatalf("message should mention the missing field notify_url, got: %s", payload.Msg)
	}
	if payload.Data.Field != "notify_url" {
		t.Fatalf("data.field = %q, want notify_url", payload.Data.Field)
	}
}

// TestAdminCreatePaymentChannelMissingCallbackMessageIsLocalized 同一条字段级错误
// 在三种语言下都要带上字段名（i18n key 三语齐全）。
func TestAdminCreatePaymentChannelMissingCallbackMessageIsLocalized(t *testing.T) {
	gin.SetMode(gin.TestMode)

	reg := provider.NewRegistry()
	reg.Register(constants.PaymentProviderEpay, "", epayadapter.NewEpayAdapter())
	svc := paymentapp.NewPaymentService(paymentapp.PaymentServiceOptions{PaymentProviderRegistry: reg})
	handler := paymenttransport.NewAdminChannelHandler(adminChannelCatalogAdapter{payments: svc})

	body := `{"name":"epay","provider_type":"epay","channel_type":"alipay","interaction_mode":"qr",` +
		`"config_json":{"epay_version":"v1","gateway_url":"https://pay.example.com","merchant_id":"10001",` +
		`"merchant_key":"merchant-secret","return_url":"https://example.com/pay"}}`

	cases := []struct {
		lang     string
		wantPart string
	}{
		{lang: "zh-CN", wantPart: "支付渠道配置缺少必填字段：notify_url"},
		{lang: "zh-TW", wantPart: "支付渠道設定缺少必填欄位：notify_url"},
		{lang: "en-US", wantPart: "Payment channel config is missing a required field: notify_url"},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/payment-channels", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("X-Lang", tc.lang)

			handler.CreatePaymentChannel(c)

			t.Logf("[%s] response body: %s", tc.lang, recorder.Body.String())
			var payload struct {
				Msg string `json:"msg"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response body failed: %v", err)
			}
			if payload.Msg != tc.wantPart {
				t.Fatalf("msg = %q, want %q", payload.Msg, tc.wantPart)
			}
		})
	}
}
