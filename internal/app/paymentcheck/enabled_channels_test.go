package paymentcheck

import (
	"context"
	"strings"
	"testing"

	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type fakeChannelLister struct {
	channels   []paymentdomain.PaymentChannel
	lastFilter paymentcontract.ChannelListFilter
}

func (f *fakeChannelLister) ListChannels(filter paymentcontract.ChannelListFilter) ([]paymentdomain.PaymentChannel, int64, error) {
	f.lastFilter = filter
	if filter.Page > 1 {
		return nil, int64(len(f.channels)), nil
	}
	return f.channels, int64(len(f.channels)), nil
}

type fakeSiteCurrencyReader struct {
	currency string
}

func (f fakeSiteCurrencyReader) GetSiteCurrency(string) (string, error) {
	return f.currency, nil
}

type fakeRegistry map[string]paymentcontract.GatewayProvider

func (f fakeRegistry) Lookup(providerType, channelType string) (paymentcontract.GatewayProvider, bool) {
	p, ok := f[strings.ToLower(strings.TrimSpace(providerType))+":"+strings.ToLower(strings.TrimSpace(channelType))]
	return p, ok
}

type fakeProvider struct {
	err error
}

func (f fakeProvider) Type() string { return "fake" }
func (f fakeProvider) ValidateConfig(jsonmap.JSON, string) error {
	return f.err
}
func (f fakeProvider) CreatePayment(_ context.Context, _ jsonmap.JSON, _ paymentcontract.GatewayCreateInput) (*paymentcontract.GatewayCreateResult, error) {
	return nil, nil
}

func TestCheckEnabledChannelsNoChannels(t *testing.T) {
	lister := &fakeChannelLister{}
	problems := CheckEnabledChannels(lister, fakeRegistry{}, fakeSiteCurrencyReader{currency: "CNY"})
	if len(problems) != 0 {
		t.Fatalf("no active channels should pass, got: %v", problems)
	}
	if !lister.lastFilter.ActiveOnly {
		t.Fatal("self-check must only read active channels")
	}
}

func TestCheckEnabledChannelsRejectsSandboxPaypal(t *testing.T) {
	lister := &fakeChannelLister{channels: []paymentdomain.PaymentChannel{
		{
			ID:           7,
			Name:         "PayPal 线上",
			ProviderType: "official",
			ChannelType:  "paypal",
			IsActive:     true,
			ConfigJSON: jsonmap.JSON{
				"client_id":     "cid",
				"client_secret": "secret",
				"base_url":      "https://api-m.sandbox.paypal.com",
				"return_url":    "https://example.com/return",
				"cancel_url":    "https://example.com/cancel",
			},
		},
	}}
	registry := fakeRegistry{
		"official:paypal": fakeProvider{},
	}

	problems := CheckEnabledChannels(lister, registry, fakeSiteCurrencyReader{currency: "CNY"})
	if len(problems) != 1 {
		t.Fatalf("expected 1 problem, got %d: %v", len(problems), problems)
	}
	msg := problems[0].Error()
	for _, want := range []string{"#7", "PayPal 线上", "sandbox", "https://api-m.paypal.com"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("problem %q should mention %q", msg, want)
		}
	}
}

func TestCheckEnabledChannelsAllowsLivePaypal(t *testing.T) {
	lister := &fakeChannelLister{channels: []paymentdomain.PaymentChannel{
		{
			ID:           8,
			Name:         "PayPal 线上",
			ProviderType: "official",
			ChannelType:  "paypal",
			IsActive:     true,
			ConfigJSON: jsonmap.JSON{
				"base_url":   "https://api-m.paypal.com",
				"return_url": "https://example.com/return",
				"cancel_url": "https://example.com/cancel",
			},
		},
	}}
	problems := CheckEnabledChannels(lister, fakeRegistry{"official:paypal": fakeProvider{}}, fakeSiteCurrencyReader{currency: "CNY"})
	if len(problems) != 0 {
		t.Fatalf("live PayPal should pass, got: %v", problems)
	}
}

func TestCheckEnabledChannelsOkpayExchangeRate(t *testing.T) {
	newOkpayChannel := func(rate string) []paymentdomain.PaymentChannel {
		cfg := jsonmap.JSON{
			"gateway_url":    "https://api.okaypay.me/shop",
			"merchant_id":    "shop-1",
			"merchant_token": "token-1",
			"return_url":     "https://shop.example.com/pay",
			"callback_url":   "https://api.example.com/api/v1/payments/callback",
		}
		if rate != "" {
			cfg["exchange_rate"] = rate
		}
		return []paymentdomain.PaymentChannel{{
			ID:           9,
			Name:         "OKPay USDT",
			ProviderType: "okpay",
			ChannelType:  "usdt",
			IsActive:     true,
			ConfigJSON:   cfg,
		}}
	}

	tests := []struct {
		name         string
		rate         string
		siteCurrency string
		wantProblem  bool
	}{
		{name: "site equals settlement allows empty rate", rate: "", siteCurrency: "USDT"},
		{name: "different currency with empty rate rejected", rate: "", siteCurrency: "CNY", wantProblem: true},
		{name: "different currency with rate one rejected", rate: "1", siteCurrency: "CNY", wantProblem: true},
		{name: "different currency with explicit rate passes", rate: "7.2", siteCurrency: "CNY"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problems := CheckEnabledChannels(
				&fakeChannelLister{channels: newOkpayChannel(tt.rate)},
				fakeRegistry{"okpay:usdt": fakeProvider{}},
				fakeSiteCurrencyReader{currency: tt.siteCurrency},
			)
			if tt.wantProblem {
				if len(problems) != 1 {
					t.Fatalf("expected 1 problem, got %d: %v", len(problems), problems)
				}
				msg := problems[0].Error()
				for _, want := range []string{"#9", "OKPay USDT", "exchange_rate", tt.siteCurrency} {
					if !strings.Contains(msg, want) {
						t.Fatalf("problem %q should mention %q", msg, want)
					}
				}
				return
			}
			if len(problems) != 0 {
				t.Fatalf("expected pass, got: %v", problems)
			}
		})
	}
}

func TestCheckEnabledChannelsSkipsWalletAndReportsUnknownProvider(t *testing.T) {
	lister := &fakeChannelLister{channels: []paymentdomain.PaymentChannel{
		{ID: 1, Name: "余额", ProviderType: "wallet", ChannelType: "wallet", IsActive: true},
		{ID: 2, Name: "未知", ProviderType: "unknown", ChannelType: "x", IsActive: true},
	}}
	problems := CheckEnabledChannels(lister, fakeRegistry{}, fakeSiteCurrencyReader{currency: "CNY"})
	if len(problems) != 1 {
		t.Fatalf("expected only the unknown provider problem, got: %v", problems)
	}
	if !strings.Contains(problems[0].Error(), "#2") || !strings.Contains(problems[0].Error(), "未注册") {
		t.Fatalf("unexpected problem: %v", problems[0])
	}
}

func TestCheckEnabledChannelsReportsProviderValidationError(t *testing.T) {
	lister := &fakeChannelLister{channels: []paymentdomain.PaymentChannel{
		{ID: 3, Name: "坏配置", ProviderType: "official", ChannelType: "stripe", IsActive: true},
	}}
	problems := CheckEnabledChannels(
		lister,
		fakeRegistry{"official:stripe": fakeProvider{err: &stubError{}}},
		fakeSiteCurrencyReader{currency: "CNY"},
	)
	if len(problems) != 1 {
		t.Fatalf("expected 1 problem, got: %v", problems)
	}
	if !strings.Contains(problems[0].Error(), "#3") || !strings.Contains(problems[0].Error(), "stub failure") {
		t.Fatalf("unexpected problem: %v", problems[0])
	}
}

type stubError struct{}

func (*stubError) Error() string { return "stub failure" }
