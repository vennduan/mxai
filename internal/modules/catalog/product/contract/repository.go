package productcontract

import (
	"time"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"github.com/shopspring/decimal"
)

// ListFilter 描述 Catalog 商品列表的持久化筛选条件。
//
// IsActive 与 OnlyActive 都是上架状态条件，分工不同：OnlyActive 是公开侧强制的
// 「必须上架」开关；IsActive 是后台可选的三态筛选，nil 不限、true 仅已上架、false 仅已下架。
type ListFilter struct {
	Page               int
	PageSize           int
	CategoryID         string
	CategoryIDs        []uint
	ExcludeProductIDs  []uint
	Search             string
	FulfillmentType    string
	StockStatus        string
	HasWholesalePrices *bool
	LowStockThreshold  int
	OnlyActive         bool
	IsActive           *bool
	WithCategory       bool
	UpdatedAfter       *time.Time
	// Sort 是前台排序键，由 Store 的白名单映射为固定 ORDER BY；白名单外一律回退默认排序。
	Sort string
	// PriceMin / PriceMax 是前台价格区间（含边界），按 products.price_amount 过滤，参数化绑定。
	PriceMin *decimal.Decimal
	PriceMax *decimal.Decimal
	// Tag 是前台标签精确匹配（tags JSON 数组中的一个元素），空值表示不过滤。
	Tag string
}

// PublicListQuery 描述前台商品列表的筛选、排序与分页参数。
//
// 字段解析与合法性判断在 transport 完成：Sort 原样下传由 Store 白名单兜底，
// PriceMin / PriceMax 解析失败时为 nil（等价于不过滤）。
type PublicListQuery struct {
	CategoryID string
	Search     string
	Sort       string
	PriceMin   *decimal.Decimal
	PriceMax   *decimal.Decimal
	Tag        string
	Page       int
	PageSize   int
}

// Repository 定义商品领域需要的持久化能力；事务适配保留在 GORM Store。
type Repository interface {
	List(filter ListFilter) ([]productdomain.Product, int64, error)
	GetBySlug(slug string, onlyActive bool) (*productdomain.Product, error)
	GetByID(id string) (*productdomain.Product, error)
	GetAdminByID(id string) (*productdomain.Product, error)
	ListByIDs(ids []uint) ([]productdomain.Product, error)
	Create(item *productdomain.Product) error
	Update(item *productdomain.Product) error
	Delete(id string) error
	CountBySlug(slug string, excludeID *string) (int64, error)
	ReserveManualStock(productID uint, quantity int) (int64, error)
	ReleaseManualStock(productID uint, quantity int) (int64, error)
	ConsumeManualStock(productID uint, quantity int) (int64, error)
	QuickUpdate(id string, fields map[string]interface{}) error
}

// SKURepository 定义商品 SKU 领域需要的持久化能力。
type SKURepository interface {
	ListByProduct(productID uint, onlyActive bool) ([]productdomain.ProductSKU, error)
	GetByID(id uint) (*productdomain.ProductSKU, error)
	GetByProductAndCode(productID uint, skuCode string) (*productdomain.ProductSKU, error)
	ListByIDs(ids []uint) ([]productdomain.ProductSKU, error)
	Create(item *productdomain.ProductSKU) error
	CreateBatch(items []productdomain.ProductSKU) error
	Update(item *productdomain.ProductSKU) error
	Delete(id uint) error
	DeleteByProduct(productID uint) error
	PurgeSoftDeletedByProductAndCode(productID uint, skuCode string) error
	ReserveManualStock(skuID uint, quantity int) (int64, error)
	ReleaseManualStock(skuID uint, quantity int) (int64, error)
	ConsumeManualStock(skuID uint, quantity int) (int64, error)
}
