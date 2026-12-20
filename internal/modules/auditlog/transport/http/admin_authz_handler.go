package auditloghttp

import (
	"strings"

	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type AuthzLogReader interface {
	ListForAdmin(filter contract.AuthzFilter) ([]domain.AuthzAuditLog, int64, error)
}

type UserLoginLogReader interface {
	ListForAdmin(filter contract.UserLoginFilter) ([]domain.UserLoginLog, int64, error)
}

// DataAccessLogReader 敏感数据访问审计的只读端口。
// 刻意只有 List，不提供 Create/Delete——本格的查询口只读，写入侧由 fulfillment 下载口负责。
type DataAccessLogReader interface {
	List(filter contract.DataAccessFilter) ([]domain.DataAccessLog, int64, error)
}

type AdminHandler struct {
	authzLogs     AuthzLogReader
	userLoginLogs UserLoginLogReader
	dataAccessLog DataAccessLogReader
}

func NewAdminHandler(authzLogs AuthzLogReader, userLoginLogs UserLoginLogReader, dataAccessLogs DataAccessLogReader) *AdminHandler {
	return &AdminHandler{authzLogs: authzLogs, userLoginLogs: userLoginLogs, dataAccessLog: dataAccessLogs}
}

// ListAuthzAuditLogs 获取权限审计日志列表
func (h *AdminHandler) ListAuthzAuditLogs(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)

	operatorAdminIDRaw := c.Query("operator_admin_id")
	targetAdminIDRaw := c.Query("target_admin_id")
	action := strings.TrimSpace(c.Query("action"))
	role := strings.TrimSpace(c.Query("role"))
	object := strings.TrimSpace(c.Query("object"))
	method := strings.TrimSpace(c.Query("method"))

	var operatorAdminID uint
	if operatorAdminIDRaw != "" {
		parsedOperatorAdminID, err := ginutil.ParseQueryUint(operatorAdminIDRaw, false)
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
			return
		}
		operatorAdminID = parsedOperatorAdminID
	}

	var targetAdminID uint
	if targetAdminIDRaw != "" {
		parsedTargetAdminID, err := ginutil.ParseQueryUint(targetAdminIDRaw, false)
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
			return
		}
		targetAdminID = parsedTargetAdminID
	}

	createdFrom, createdTo, err := ginutil.ParseQueryTimeRange(c, "created_from", "created_to")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}

	items, total, err := h.authzLogs.ListForAdmin(contract.AuthzFilter{
		Page:            page,
		PageSize:        pageSize,
		OperatorAdminID: operatorAdminID,
		TargetAdminID:   targetAdminID,
		Action:          action,
		Role:            role,
		Object:          object,
		Method:          method,
		CreatedFrom:     createdFrom,
		CreatedTo:       createdTo,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.config_fetch_failed", err)
		return
	}

	pagination := response.BuildPagination(page, pageSize, total)
	response.SuccessWithPage(c, items, pagination)
}

// ListDataAccessLogs 查询敏感数据访问审计（"谁在什么时候取走了哪类数据的多少行"）。
//
// 只读、只回审计元数据：响应里没有任何内容列，本表也不存 payload 明文，因此"页面不出现
// 明文"是结构性成立的，而非靠前端裁剪。新增筛选参数时保持该约束——不要加任何能按被取走
// 内容检索的条件。分页口径与其它 admin 列表一致（ginutil.ParsePagination + BuildPagination）。
func (h *AdminHandler) ListDataAccessLogs(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)

	resourceType := strings.TrimSpace(c.Query("resource_type"))
	resourceIDRaw := c.Query("resource_id")
	resourceNo := strings.TrimSpace(c.Query("resource_no"))
	operatorAdminIDRaw := c.Query("operator_admin_id")
	operatorUsername := strings.TrimSpace(c.Query("operator_username"))
	action := strings.TrimSpace(c.Query("action"))
	requestID := strings.TrimSpace(c.Query("request_id"))

	var resourceID uint
	if resourceIDRaw != "" {
		parsed, err := ginutil.ParseQueryUint(resourceIDRaw, false)
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
			return
		}
		resourceID = parsed
	}

	var operatorAdminID uint
	if operatorAdminIDRaw != "" {
		parsed, err := ginutil.ParseQueryUint(operatorAdminIDRaw, false)
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
			return
		}
		operatorAdminID = parsed
	}

	createdFrom, createdTo, err := ginutil.ParseQueryTimeRange(c, "created_from", "created_to")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}

	items, total, err := h.dataAccessLog.List(contract.DataAccessFilter{
		Page:             page,
		PageSize:         pageSize,
		ResourceType:     resourceType,
		ResourceID:       resourceID,
		ResourceNo:       resourceNo,
		OperatorAdminID:  operatorAdminID,
		OperatorUsername: operatorUsername,
		Action:           action,
		RequestID:        requestID,
		CreatedFrom:      createdFrom,
		CreatedTo:        createdTo,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.data_access_log_fetch_failed", err)
		return
	}

	pagination := response.BuildPagination(page, pageSize, total)
	response.SuccessWithPage(c, items, pagination)
}
