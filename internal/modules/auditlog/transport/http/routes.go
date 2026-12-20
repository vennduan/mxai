package auditloghttp

import "github.com/gin-gonic/gin"

func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	admin.GET("/authz/audit-logs", handler.ListAuthzAuditLogs)
	admin.GET("/user-login-logs", handler.GetUserLoginLogs)
	// 敏感数据访问审计查询口（只读）。路径与 internal/authz/bootstrap.go 里
	// system_admin 的 "/admin/data-access-logs" GET 种子逐字对应，改一处必须改另一处，
	// 否则 internal/app/httpserver/rbac_coverage_test.go 在构建期即失败。
	admin.GET("/data-access-logs", handler.ListDataAccessLogs)
}

func RegisterUserRoutes(user gin.IRoutes, handler *UserHandler) {
	user.GET("/me/login-logs", handler.GetMyLoginLogs)
}
