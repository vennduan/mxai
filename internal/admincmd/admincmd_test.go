package admincmd

import (
	"strings"
	"testing"
)

// 帮助文档在运维人员的 `mxai admin <subcommand>` 终端里显示，不能引用
// 已经废弃的制品名。
func TestUsageNamesDeployedProduct(t *testing.T) {
	t.Parallel()

	usage := usageText()
	for _, retired := range []string{"dujiao-api", "dujiao-next", "Dujiao-Next"} {
		if strings.Contains(usage, retired) {
			t.Errorf("usage text still references retired binary name %q", retired)
		}
	}
	if !strings.Contains(usage, "mxai admin") {
		t.Errorf("usage text does not name the deployed product `mxai`;\n%s", usage)
	}
}

// 确保帮助文档覆盖全部已知子命令。
func TestUsageListsAllAdminSubcommands(t *testing.T) {
	t.Parallel()

	usage := usageText()
	for _, want := range []string{"list-admins", "reset-2fa", "reset-password"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage text is missing the admin subcommand %q", want)
		}
	}
}
