// Package paymentcheck 在进程启动时对已启用的支付渠道做硬校验。
//
// 背景：PayPal 空 base_url 曾被 Normalize 静默填成 sandbox、OKPay 空 exchange_rate
// 曾被静默填成 1，导致配置错误不报错、线上静默收假钱/错价。保存时校验也覆盖不到
// 历史渠道或直接导入的配置，所以在启动路径上再兜一层。
package paymentcheck

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/dujiao-next/internal/constants"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/okpay"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/paypal"
)

// pageSize 是翻页读取启用渠道时的页大小，避免默认分页只检查第一页。
const pageSize = 200

// ChannelLister 是启动自检需要的渠道读取端口，*paymentapp.PaymentService 满足该接口。
type ChannelLister interface {
	ListChannels(filter paymentcontract.ChannelListFilter) ([]paymentdomain.PaymentChannel, int64, error)
}

// SiteCurrencyReader 是读取站点币种的端口，*settingsapp.Service 满足该接口。
type SiteCurrencyReader interface {
	GetSiteCurrency(defaultValue string) (string, error)
}

// CheckEnabledChannels 对全部已启用渠道逐一执行 provider 的 ValidateConfig，
// 并补充 PayPal 沙箱地址、OKPay 汇率错配两类硬校验。
// 返回全部问题（不短路），方便启动日志一次列清楚；调用方应据此 Fatal。
func CheckEnabledChannels(channels ChannelLister, registry paymentcontract.GatewayRegistry, settings SiteCurrencyReader) []error {
	if channels == nil {
		return []error{fmt.Errorf("支付渠道启动自检无法读取渠道列表：channels 为 nil")}
	}
	if registry == nil {
		return []error{fmt.Errorf("支付渠道启动自检无法校验：provider registry 为 nil")}
	}

	siteCurrency := constants.SiteCurrencyDefault
	if settings != nil {
		value, err := settings.GetSiteCurrency(constants.SiteCurrencyDefault)
		if err != nil {
			return []error{fmt.Errorf("支付渠道启动自检读取站点币种失败: %w", err)}
		}
		if normalized := strings.ToUpper(strings.TrimSpace(value)); normalized != "" {
			siteCurrency = normalized
		}
	}

	active, err := listAllActiveChannels(channels)
	if err != nil {
		return []error{fmt.Errorf("支付渠道启动自检读取启用渠道失败: %w", err)}
	}

	problems := make([]error, 0)
	for idx := range active {
		channel := &active[idx]
		providerType := strings.ToLower(strings.TrimSpace(channel.ProviderType))
		channelType := strings.ToLower(strings.TrimSpace(channel.ChannelType))

		// wallet 是内部余额通道，没有 native adapter，不参与配置校验。
		if providerType == constants.PaymentProviderWallet {
			continue
		}

		provider, ok := registry.Lookup(channel.ProviderType, channel.ChannelType)
		if !ok {
			problems = append(problems, channelProblem(channel, fmt.Errorf("未注册的支付渠道适配器 provider_type=%s channel_type=%s", channel.ProviderType, channel.ChannelType)))
			continue
		}

		validateParam := channelType
		if providerType == constants.PaymentProviderOfficial {
			validateParam = strings.ToLower(strings.TrimSpace(channel.InteractionMode))
		}
		if err := provider.ValidateConfig(channel.ConfigJSON, validateParam); err != nil {
			problems = append(problems, channelProblem(channel, err))
			continue
		}

		if providerType == constants.PaymentProviderOfficial && channelType == constants.PaymentChannelTypePaypal {
			if err := checkPaypalLiveBaseURL(channel); err != nil {
				problems = append(problems, channelProblem(channel, err))
			}
		}
		if providerType == constants.PaymentProviderOkpay {
			if err := checkOkpayExchangeRate(channel, siteCurrency); err != nil {
				problems = append(problems, channelProblem(channel, err))
			}
		}
	}
	return problems
}

func listAllActiveChannels(channels ChannelLister) ([]paymentdomain.PaymentChannel, error) {
	all := make([]paymentdomain.PaymentChannel, 0)
	for page := 1; ; page++ {
		items, total, err := channels.ListChannels(paymentcontract.ChannelListFilter{
			Page:       page,
			PageSize:   pageSize,
			ActiveOnly: true,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) == 0 || len(all) >= int(total) {
			return all, nil
		}
	}
}

func channelProblem(channel *paymentdomain.PaymentChannel, err error) error {
	return fmt.Errorf("渠道 #%d %q (provider=%s channel=%s): %w",
		channel.ID, channel.Name, channel.ProviderType, channel.ChannelType, err)
}

// checkPaypalLiveBaseURL 拦截仍指向 sandbox 的 PayPal base_url：线上用沙箱会收不到真钱。
func checkPaypalLiveBaseURL(channel *paymentdomain.PaymentChannel) error {
	cfg, err := paypal.ParseConfig(channel.ConfigJSON)
	if err != nil {
		// 配置结构错误已由 provider.ValidateConfig 报出，这里不重复。
		return nil
	}
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		return fmt.Errorf("PayPal base_url 不能为空；生产请填 https://api-m.paypal.com，不要使用沙箱地址")
	}
	parsed, parseErr := url.Parse(baseURL)
	if parseErr != nil {
		return nil
	}
	if strings.Contains(strings.ToLower(parsed.Hostname()), "sandbox") {
		return fmt.Errorf("PayPal base_url 指向沙箱环境 %q，线上会收不到真实付款；请改为 https://api-m.paypal.com", baseURL)
	}
	return nil
}

// checkOkpayExchangeRate 在结算币种与站点币种不一致时要求显式配置非 1 的汇率。
func checkOkpayExchangeRate(channel *paymentdomain.PaymentChannel, siteCurrency string) error {
	cfg, err := okpay.ParseConfig(channel.ConfigJSON)
	if err != nil {
		// 配置结构错误已由 provider.ValidateConfig 报出，这里不重复。
		return nil
	}
	targetCurrency := strings.TrimSpace(cfg.Coin)
	if targetCurrency == "" {
		targetCurrency = okpay.ResolveCoin(channel.ChannelType)
	}
	if err := okpay.ValidateExchangeRateForTarget(cfg, targetCurrency, siteCurrency); err != nil {
		return fmt.Errorf("%w；请填写 exchange_rate（站点币种 %s，结算币种 %s），站点币种与结算币种不一致时不能用 1:1",
			err, siteCurrency, strings.ToUpper(strings.TrimSpace(targetCurrency)))
	}
	return nil
}
