package domain

import "time"

// 敏感数据访问审计的资源类型与动作枚举（集中于此，供各模块适配器引用）。
const (
	// DataAccessResourceFulfillment 订单交付内容（含卡密明文）。
	DataAccessResourceFulfillment = "fulfillment"
)

const (
	// DataAccessActionDownload 管理端下载/导出敏感内容。
	DataAccessActionDownload = "download"
)

// DataAccessLog 敏感数据访问审计日志
//
// 说明：用于记录「哪个管理员在什么时候取走了哪一类数据的多少行」，只记访问事实，
// 不记被取走的内容本身——审计表一旦存有明文就等于第二个明文库。因此本类型
// 刻意不提供 detail / payload 之类的自由文本字段，新增字段时必须保持该约束。
type DataAccessLog struct {
	ID               uint      `gorm:"primarykey" json:"id"`
	ResourceType     string    `gorm:"type:varchar(40);index;not null" json:"resource_type"`
	ResourceID       uint      `gorm:"index;not null" json:"resource_id"`
	ResourceNo       string    `gorm:"type:varchar(64);index;not null;default:''" json:"resource_no"`
	OperatorAdminID  uint      `gorm:"index;not null" json:"operator_admin_id"`
	OperatorUsername string    `gorm:"type:varchar(100);index;not null;default:''" json:"operator_username"`
	Action           string    `gorm:"type:varchar(64);index;not null" json:"action"`
	RecordCount      int       `gorm:"not null;default:0" json:"record_count"`
	RequestID        string    `gorm:"type:varchar(64);index;not null;default:''" json:"request_id"`
	ClientIP         string    `gorm:"type:varchar(64);index" json:"client_ip"` // 客户端IP，口径同 AdminLoginLog.client_ip
	CreatedAt        time.Time `gorm:"index" json:"created_at"`
}

// TableName 指定表名
func (DataAccessLog) TableName() string {
	return "data_access_logs"
}
