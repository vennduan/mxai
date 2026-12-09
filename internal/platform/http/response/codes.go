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
	// CodeBadGateway 表示上游依赖返回了无效/拒绝的响应（如 SMTP 拒绝凭据）。
	// 配合真实 HTTP 502 返回，与 500「本服务自身故障」区分开，避免监控值班分错。
	CodeBadGateway = 502
)
