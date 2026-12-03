package settingssecurity

import (
	"github.com/dujiao-next/internal/constants"
	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// AdminSecuritySetting 后台安全策略。RequireAdmin2FA 默认开启，
// 关闭后未绑定的超管可直接登录，用于紧急回退。
type AdminSecuritySetting struct {
	RequireAdmin2FA bool `json:"require_admin_2fa"`
}

// DefaultAdminSecuritySetting 新安装与缺失字段时的默认值：强制超管 2FA。
func DefaultAdminSecuritySetting() AdminSecuritySetting {
	return AdminSecuritySetting{RequireAdmin2FA: true}
}

// DecodeAdminSecuritySetting 从持久化 JSON 解码，缺失字段沿用 fallback。
func DecodeAdminSecuritySetting(raw jsonmap.JSON, fallback AdminSecuritySetting) AdminSecuritySetting {
	next := fallback
	if raw == nil {
		return next
	}
	next.RequireAdmin2FA = settingsvalue.ReadBool(raw, constants.SettingFieldRequireAdmin2FA, next.RequireAdmin2FA)
	return next
}

// EncodeAdminSecuritySetting 转换为 settings 存储结构。
func EncodeAdminSecuritySetting(setting AdminSecuritySetting) jsonmap.JSON {
	return jsonmap.JSON{
		constants.SettingFieldRequireAdmin2FA: setting.RequireAdmin2FA,
	}
}

// NormalizeAdminSecuritySettingJSON 是 Registry 使用的原始 JSON 写入策略。
func NormalizeAdminSecuritySettingJSON(raw jsonmap.JSON) jsonmap.JSON {
	return EncodeAdminSecuritySetting(DecodeAdminSecuritySetting(raw, DefaultAdminSecuritySetting()))
}
