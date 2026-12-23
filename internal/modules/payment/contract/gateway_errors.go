package contract

import (
	"errors"
	"fmt"
)

var (
	ErrGatewayConfigInvalid      = errors.New("payment provider config invalid")
	ErrGatewayRequestFailed      = errors.New("payment provider request failed")
	ErrGatewayResponseInvalid    = errors.New("payment provider response invalid")
	ErrGatewaySignatureInvalid   = errors.New("payment provider signature invalid")
	ErrGatewayAuthFailed         = errors.New("payment provider auth failed")
	ErrGatewayUnsupportedChannel = errors.New("payment channel type not supported by provider")
	ErrGatewayProviderNotFound   = errors.New("payment provider not found in registry")
)

// GatewayConfigFieldError 表示 provider 配置缺少某个必填字段（字段级错误）。
//
// 用途：后台保存支付渠道时，把笼统的「配置不完整」细化到字段级——
// 带上缺失的 config_json 字段名（如 notify_url），运营一眼能看出少填哪一项，
// 前端也能据此把对应输入框标红。
type GatewayConfigFieldError struct {
	Field  string // 缺失的 config_json 字段名
	Reason string // 缺失原因（可为空）
}

func (e *GatewayConfigFieldError) Error() string {
	if e == nil {
		return ""
	}
	msg := ErrGatewayConfigInvalid.Error()
	if e.Field != "" {
		msg = fmt.Sprintf("%s: %s", msg, e.Field)
	}
	if e.Reason != "" {
		msg = fmt.Sprintf("%s %s", msg, e.Reason)
	}
	return msg
}

// Unwrap 让 errors.Is(err, ErrGatewayConfigInvalid) 继续成立，
// 既有「配置非法」的判定与日志不受影响。
func (e *GatewayConfigFieldError) Unwrap() error { return ErrGatewayConfigInvalid }
