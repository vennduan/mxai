package application

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
)

// 敏感数据访问审计的显式失败原因。与权限审计（AuthzService.Record 在缺依赖时
// 静默 return nil）相反，本服务刻意把「写不进去」变成可感知的错误：调用方据此
// 拒绝下发敏感内容，避免退化成「看起来有审计、实际零记录」的无声失败。
//
// 注意与字段截断的分工：入库前把会变长的字段 clamp 到列宽（见 clampToWidth），
// 这是「可控输入规范化」，不消耗上面的失败语义——store/依赖真失败时 Record
// 仍然报错、handler 仍然 fail-closed。截断只防 Postgres 严格模式因超长值拒插
// 而把一次合法下载误判成审计失败（SQLite 不校验列宽，问题只在 Postgres 显形）。
var (
	ErrDataAccessRecorderUnavailable = errors.New("data access audit recorder unavailable")
	ErrDataAccessInvalidInput        = errors.New("data access audit input invalid")
)

// 列宽上限，与 domain/data_access.go 的 varchar 定义保持一致。
const (
	dataAccessResourceNoMaxRunes = 64  // resource_no varchar(64)
	dataAccessUsernameMaxRunes   = 100 // operator_username varchar(100)
	dataAccessRequestIDMaxRunes  = 64  // request_id varchar(64)
)

// clampToWidth 按 rune（而非 byte）截断到 n 个字符。
// Postgres 的 varchar(n) 以字符计，按 byte 截会把中文用户名切成乱码；
// 这里保证截断结果始终是完整 rune 序列且长度 ≤ n。
func clampToWidth(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	count := 0
	for index := range s {
		if count == n {
			return s[:index]
		}
		count++
	}
	return s
}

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
	ClientIP         string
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
		ResourceNo:       clampToWidth(strings.TrimSpace(input.ResourceNo), dataAccessResourceNoMaxRunes),
		OperatorAdminID:  input.OperatorAdminID,
		OperatorUsername: clampToWidth(strings.TrimSpace(input.OperatorUsername), dataAccessUsernameMaxRunes),
		Action:           strings.TrimSpace(input.Action),
		RecordCount:      input.RecordCount,
		RequestID:        clampToWidth(strings.TrimSpace(input.RequestID), dataAccessRequestIDMaxRunes),
		ClientIP:         strings.TrimSpace(input.ClientIP),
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
