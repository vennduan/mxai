package contract

import (
	"time"

	"github.com/dujiao-next/internal/modules/auditlog/domain"
)

type UserLoginFilter struct {
	Page        int
	PageSize    int
	UserID      uint
	Email       string
	Status      string
	FailReason  string
	ClientIP    string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
}

type AuthzFilter struct {
	Page            int
	PageSize        int
	OperatorAdminID uint
	TargetAdminID   uint
	Action          string
	Role            string
	Object          string
	Method          string
	CreatedFrom     *time.Time
	CreatedTo       *time.Time
}

type AdminLoginFilter struct {
	Page      int
	PageSize  int
	AdminID   *uint
	Username  string
	EventType string
	Status    string
}

// DataAccessFilter 敏感数据访问审计查询条件。
//
// 只承载「访问事实」的检索维度：谁（operator）、取了什么类别/编号的数据（resource）、
// 什么动作、什么时间。绝不含内容列——本表本身不存 payload 明文，筛选条件同样不得
// 提供按内容检索的入口（那会把审计表变成可反查明文库的接口）。
// 除 OperatorUsername 外一律精确匹配，与本模块其它审计 store 的过滤口径一致；
// OperatorUsername 走大小写不敏感的包含匹配（见 gormstore 注释）。
type DataAccessFilter struct {
	Page             int
	PageSize         int
	ResourceType     string
	ResourceID       uint
	ResourceNo       string
	OperatorAdminID  uint
	OperatorUsername string
	Action           string
	RequestID        string
	CreatedFrom      *time.Time
	CreatedTo        *time.Time
}

type UserLoginRepository interface {
	Create(log *domain.UserLoginLog) error
	ListAdmin(filter UserLoginFilter) ([]domain.UserLoginLog, int64, error)
	ListByUser(userID uint, page, pageSize int) ([]domain.UserLoginLog, int64, error)
}

type AuthzRepository interface {
	Create(log *domain.AuthzAuditLog) error
	ListAdmin(filter AuthzFilter) ([]domain.AuthzAuditLog, int64, error)
}

type AdminLoginRepository interface {
	Create(log *domain.AdminLoginLog) error
	List(filter AdminLoginFilter) ([]domain.AdminLoginLog, int64, error)
}

// DataAccessRepository 敏感数据访问审计存储端口。
type DataAccessRepository interface {
	Create(log *domain.DataAccessLog) error
	List(filter DataAccessFilter) ([]domain.DataAccessLog, int64, error)
}
