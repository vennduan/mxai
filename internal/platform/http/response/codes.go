package response

const (
	CodeOK              = 0
	CodeBadRequest      = 400
	CodeUnauthorized    = 401
	CodeForbidden       = 403
	CodeNotFound        = 404
	CodeTooManyRequests = 429
	CodeInternal        = 500
	// CodeServiceUnavailable 表示服务依赖未就绪（如 SMTP 未配置）。配合真实 HTTP 503 返回。
	CodeServiceUnavailable = 503
	// CodeGatewayTimeout 表示服务依赖可达性失败（如 SMTP 连接超时）。配合真实 HTTP 504 返回。
	CodeGatewayTimeout = 504
)
