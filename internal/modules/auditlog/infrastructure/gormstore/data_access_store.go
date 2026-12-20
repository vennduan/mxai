package gormstore

import (
	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"

	"gorm.io/gorm"
)

// DataAccessStore GORM 敏感数据访问审计存储。
type DataAccessStore struct {
	db *gorm.DB
}

func NewDataAccessStore(db *gorm.DB) *DataAccessStore {
	return &DataAccessStore{db: db}
}

// Create 创建敏感数据访问审计记录
func (r *DataAccessStore) Create(log *domain.DataAccessLog) error {
	if log == nil {
		return nil
	}
	return r.db.Create(log).Error
}

// List 管理端查询敏感数据访问审计记录
func (r *DataAccessStore) List(filter contract.DataAccessFilter) ([]domain.DataAccessLog, int64, error) {
	query := r.db.Model(&domain.DataAccessLog{})
	if filter.ResourceType != "" {
		query = query.Where("resource_type = ?", filter.ResourceType)
	}
	if filter.ResourceID != 0 {
		query = query.Where("resource_id = ?", filter.ResourceID)
	}
	if filter.ResourceNo != "" {
		query = query.Where("resource_no = ?", filter.ResourceNo)
	}
	if filter.OperatorAdminID != 0 {
		query = query.Where("operator_admin_id = ?", filter.OperatorAdminID)
	}
	if filter.OperatorUsername != "" {
		// 查「谁取走过数据」时管理员往往只记得名字片段，故做包含匹配。
		// 用 LOWER(col) LIKE LOWER(?) 而非裸 LIKE（card_secret store 同款写法）：
		// SQLite 的 LIKE 对 ASCII 大小写不敏感而 Postgres 敏感，LOWER 包裹后两库语义一致。
		query = query.Where("LOWER(operator_username) LIKE LOWER(?)", "%"+filter.OperatorUsername+"%")
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.RequestID != "" {
		query = query.Where("request_id = ?", filter.RequestID)
	}
	if filter.CreatedFrom != nil {
		query = query.Where("created_at >= ?", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		query = query.Where("created_at <= ?", *filter.CreatedTo)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	query = gormutil.ApplyPagination(query, filter.Page, filter.PageSize)

	logs := make([]domain.DataAccessLog, 0)
	if err := query.Order("id DESC").Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

var _ contract.DataAccessRepository = (*DataAccessStore)(nil)
