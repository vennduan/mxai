package application

import (
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
)

// 敏感数据访问审计的显式失败原因。与权限审计（AuthzService.Record 在缺依赖时
// 静默 return nil）相反，本服务刻意把「写不进去」变成可感知的错误：调用方据此
// 拒绝下发敏感内容，避免退化成「看起来有审计、实际零记录」的无声失败。
var (
	ErrDataAccessRecorderUnavailable = errors.New("data access audit recorder unavailable")
	ErrDataAccessInvalidInput        = errors.New("data access audit input invalid")
)

// DataAccessRecord 敏感数据访问审计记录输入。
// 注意：本结构只承载访问事实，绝不含被取走的内容本身。
type DataAccessRecord struct {
	ResourceType     string
	ResourceID       uint
	ResourceNo       string
	OperatorAdminID  uint
	OperatorUsername string
	Action           string
	RecordCount      int
	RequestID        string
}

// DataAccessService 敏感数据访问审计服务
type DataAccessService struct {
	repo contract.DataAccessRepository
}

// NewDataAccessService 创建敏感数据访问审计服务
func NewDataAccessService(repo contract.DataAccessRepository) *DataAccessService {
	return &DataAccessService{repo: repo}
}

// Record 写入一条敏感数据访问审计记录。
// 缺依赖或关键字段非法时返回错误而非静默跳过，以便调用方 fail-closed。
func (s *DataAccessService) Record(input DataAccessRecord) error {
	if s == nil || s.repo == nil {
		return ErrDataAccessRecorderUnavailable
	}
	if strings.TrimSpace(input.ResourceType) == "" {
		return ErrDataAccessInvalidInput
	}
	if strings.TrimSpace(input.Action) == "" {
		return ErrDataAccessInvalidInput
	}
	if input.OperatorAdminID == 0 {
		return ErrDataAccessInvalidInput
	}
	if input.RecordCount < 0 {
		return ErrDataAccessInvalidInput
	}

	item := &domain.DataAccessLog{
		ResourceType:     strings.TrimSpace(input.ResourceType),
		ResourceID:       input.ResourceID,
		ResourceNo:       strings.TrimSpace(input.ResourceNo),
		OperatorAdminID:  input.OperatorAdminID,
		OperatorUsername: strings.TrimSpace(input.OperatorUsername),
		Action:           strings.TrimSpace(input.Action),
		RecordCount:      input.RecordCount,
		RequestID:        strings.TrimSpace(input.RequestID),
		CreatedAt:        time.Now(),
	}
	return s.repo.Create(item)
}

// List 查询敏感数据访问审计记录（只读，不含任何内容字段）。
func (s *DataAccessService) List(filter contract.DataAccessFilter) ([]domain.DataAccessLog, int64, error) {
	if s == nil || s.repo == nil {
		return []domain.DataAccessLog{}, 0, ErrDataAccessRecorderUnavailable
	}
	return s.repo.List(filter)
}
