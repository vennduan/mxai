package contract

import (
	"errors"

	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
)

var (
	ErrConfigInvalid          = settingsmessaging.ErrNotificationConfigInvalid
	ErrSendFailed             = errors.New("notification send failed")
	ErrEventInvalid           = errors.New("notification event invalid")
	ErrInvalidEmail           = errors.New("invalid email")
	ErrEmailServiceDisabled   = errors.New("email service disabled")
	ErrEmailNotConfigured     = errors.New("email service not configured")
	ErrEmailRecipientRejected = errors.New("email recipient rejected")
	// ErrEmailConnectFailed 表示 SMTP 服务器连不上（域名不可达、端口不通、连接超时）。
	// 与「未配置」区分开，运维据此判断是改配置还是查网络/防火墙。
	ErrEmailConnectFailed = errors.New("email server unreachable")
	// ErrEmailAuthFailed 表示连上了但认证被拒（账号/密码/授权码错误，或被服务商封锁）。
	ErrEmailAuthFailed = errors.New("email auth failed")
)
