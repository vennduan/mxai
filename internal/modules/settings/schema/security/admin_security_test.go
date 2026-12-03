package settingssecurity

import (
	"testing"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

func TestAdminSecuritySettingDefaultsToRequired(t *testing.T) {
	if !DefaultAdminSecuritySetting().RequireAdmin2FA {
		t.Fatal("require_admin_2fa must default to true")
	}
	decoded := DecodeAdminSecuritySetting(jsonmap.JSON{}, DefaultAdminSecuritySetting())
	if !decoded.RequireAdmin2FA {
		t.Fatal("missing field must keep the default true")
	}
}

func TestAdminSecuritySettingHonorsExplicitFalse(t *testing.T) {
	raw := jsonmap.JSON{constants.SettingFieldRequireAdmin2FA: false}
	decoded := DecodeAdminSecuritySetting(raw, DefaultAdminSecuritySetting())
	if decoded.RequireAdmin2FA {
		t.Fatal("explicit false must disable the requirement")
	}
	normalized := NormalizeAdminSecuritySettingJSON(raw)
	if normalized[constants.SettingFieldRequireAdmin2FA] != false {
		t.Fatalf("normalized value mismatch: %#v", normalized)
	}
}
