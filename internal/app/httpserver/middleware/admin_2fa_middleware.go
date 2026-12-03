package middleware

import (
	"net/http"

	"github.com/dujiao-next/internal/authz"
	"github.com/dujiao-next/internal/i18n"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// admin2FABindingRequiredCode 是拦截响应的稳定机器码，前端据此跳转绑定页。
const admin2FABindingRequiredCode = "admin_2fa_binding_required"

// admin2FAAllowlist 是未绑定超管仍可访问的接口：读取状态、发起绑定、完成绑定，
// 以及登录后前端初始化权限所必需的 /authz/me。
var admin2FAAllowlist = map[string]struct{}{
	"GET /admin/2fa/status":  {},
	"POST /admin/2fa/setup":  {},
	"POST /admin/2fa/enable": {},
	"GET /admin/authz/me":    {},
}

// Admin2FARequirementProvider 提供「是否强制超管绑定 2FA」的运行时开关。
// 实现方读取 settings 中的 admin_security_config；返回 false 表示策略关闭。
type Admin2FARequirementProvider interface {
	IsAdmin2FARequired() bool
}

// RequireSuperAdmin2FA 拦截未绑定 2FA 的超级管理员：策略开启时只放行绑定相关接口。
// 普通管理员与已绑定 2FA 的超管不受影响；provider 为空时按策略开启处理（fail closed）。
func RequireSuperAdmin2FA(provider Admin2FARequirementProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !ginutil.IsSuperAdmin(c) {
			c.Next()
			return
		}
		if adminTotpEnabled(c) {
			c.Next()
			return
		}
		if provider != nil && !provider.IsAdmin2FARequired() {
			c.Next()
			return
		}

		resource := c.FullPath()
		if resource == "" {
			resource = c.Request.URL.Path
		}
		if _, allowed := admin2FAAllowlist[c.Request.Method+" "+authz.NormalizeObject(resource)]; allowed {
			c.Next()
			return
		}

		msg := i18n.T(i18n.ResolveLocale(c), "error.admin_2fa_binding_required")
		data := gin.H{"code": admin2FABindingRequiredCode}
		if requestID := getRequestID(c); requestID != "" {
			data["request_id"] = requestID
		}
		c.JSON(http.StatusOK, gin.H{
			"status_code": response.CodeForbidden,
			"msg":         msg,
			"data":        data,
		})
		c.Abort()
	}
}

// adminTotpEnabled 读取 JWT 中间件注入的 2FA 状态；未知时按未绑定处理。
func adminTotpEnabled(c *gin.Context) bool {
	value, exists := c.Get(adminTotpEnabledContextKey)
	if !exists {
		return false
	}
	enabled, ok := value.(bool)
	return ok && enabled
}
