package gatewayconfig_test

import (
	"errors"
	"testing"

	paymentapp "github.com/dujiao-next/internal/modules/payment/application"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// epayChannelWithConfig 造一个除 config 外的字段都合法的 epay 渠道。
func epayChannelWithConfig(config jsonmap.JSON) *paymentdomain.PaymentChannel {
	return &paymentdomain.PaymentChannel{
		ProviderType:    constants.PaymentProviderEpay,
		ChannelType:     constants.PaymentChannelTypeAlipay,
		InteractionMode: constants.PaymentInteractionQR,
		FeeRate:         money.FromDecimal(decimal.Zero),
		ConfigJSON:      config,
	}
}

// TestValidateChannelEpayMissingCallbackReportsMissingField 缺回调 / 返回地址时，
// 错误必须能定位到具体字段（config_json 的键名），而不是笼统的「配置不完整」：
// 后台要靠这个字段名把对应输入框标红。
func TestValidateChannelEpayMissingCallbackReportsMissingField(t *testing.T) {
	cases := []struct {
		name      string
		config    jsonmap.JSON
		wantField string
	}{
		{
			name: "missing notify_url",
			config: jsonmap.JSON{
				"epay_version": "v1",
				"gateway_url":  "https://pay.example.com",
				"merchant_id":  "10001",
				"merchant_key": "merchant-secret",
				"return_url":   "https://example.com/pay",
			},
			wantField: "notify_url",
		},
		{
			name: "missing return_url",
			config: jsonmap.JSON{
				"epay_version": "v1",
				"gateway_url":  "https://pay.example.com",
				"merchant_id":  "10001",
				"merchant_key": "merchant-secret",
				"notify_url":   "https://example.com/api/v1/payments/callback",
			},
			wantField: "return_url",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := buildMinimalPaymentServiceWithRegistry(t)
			err := svc.ValidateChannel(epayChannelWithConfig(tc.config))
			if err == nil {
				t.Fatalf("ValidateChannel should reject epay channel with missing %s", tc.wantField)
			}
			if !errors.Is(err, paymentapp.ErrPaymentChannelConfigInvalid) {
				t.Fatalf("error should be ErrPaymentChannelConfigInvalid, got: %v", err)
			}
			var fieldErr *paymentcontract.GatewayConfigFieldError
			if !errors.As(err, &fieldErr) {
				t.Fatalf("error should carry the missing config field, got: %v", err)
			}
			if fieldErr.Field != tc.wantField {
				t.Fatalf("missing field = %q, want %q", fieldErr.Field, tc.wantField)
			}
		})
	}
}
