package productadmin

import (
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
)

// ProductRepository 是商品管理用例所需的最小商品端口。
type ProductRepository interface {
	GetByID(id string) (*productdomain.Product, error)
	GetAdminByID(id string) (*productdomain.Product, error)
	QuickUpdate(id string, fields map[string]interface{}) error
}

// CategoryRepository 是商品上架分类校验所需的最小分类端口。
type CategoryRepository interface {
	productdomain.CategoryAssignmentRepository
}

// CardSecretStockRepository 提供删除商品前的库存占用检查。
type CardSecretStockRepository interface {
	CountAvailable(productID, skuID uint) (int64, error)
	CountReserved(productID, skuID uint) (int64, error)
}

// OrderHistoryRepository 提供删除商品前的成交记录检查。
type OrderHistoryRepository interface {
	CountOrderItemsByProduct(productID uint) (int64, error)
}

// DerivedTierPurger 在商品软删后清理其图片派生档（原图保留）。
// 由上传模块的 localstore 实现（见 upload/contract.DerivedTierCleaner）：
// 商品模块只持有这个窄端口，档位命名与落盘规则都留在上传侧。
type DerivedTierPurger interface {
	CleanDerivedTiers(originalURLs []string, dryRun bool) (targets []string, err error)
}

// DerivedTierPurgeOptions 控制软删时的派生档清理行为（来自 upload 配置）。
type DerivedTierPurgeOptions struct {
	// Enabled=false 时完全跳过清理（回退旧行为：只软删、留孤儿档）。
	Enabled bool
	// DryRun=true 时只做 dry-run：记录将要清理的档位、不删文件。
	DryRun bool
}

type ProductDeleteRepository interface {
	Delete(id string) error
}

type CardSecretDeleteRepository interface {
	DeleteByProduct(productID uint) error
}

type CardSecretBatchDeleteRepository interface {
	DeleteByProduct(productID uint) error
}

type SKUDeleteRepository interface {
	DeleteByProduct(productID uint) error
}

// MemberLevelPriceDeleteRepository 清理某商品的价格行；会员等级价与用户专属价共用。
type MemberLevelPriceDeleteRepository interface {
	DeleteByProduct(productID uint) error
}

type CartDeleteRepository interface {
	DeleteByProduct(productID uint) error
}

type ProductMappingDeleteRepository interface {
	DeleteByLocalProduct(productID uint) error
}

// DeleteRepositories 是一次商品级联删除事务中绑定的全部窄端口。
type DeleteRepositories struct {
	Products          ProductDeleteRepository
	CardSecrets       CardSecretDeleteRepository
	CardSecretBatches CardSecretBatchDeleteRepository
	SKUs              SKUDeleteRepository
	MemberLevelPrices MemberLevelPriceDeleteRepository
	UserPrices        MemberLevelPriceDeleteRepository
	Carts             CartDeleteRepository
	ProductMappings   ProductMappingDeleteRepository
}

// UnitOfWork 隔离应用层与具体数据库事务实现。
type UnitOfWork interface {
	WithinTransaction(fn func(DeleteRepositories) error) error
}

type Options struct {
	Products     ProductRepository
	Categories   CategoryRepository
	CardSecrets  CardSecretStockRepository
	Orders       OrderHistoryRepository
	Transactions UnitOfWork
	// DerivedPurger 是软删后清理派生档的端口；nil 或 PurgeOpts.Enabled=false 时跳过清理。
	DerivedPurger DerivedTierPurger
	PurgeOpts     DerivedTierPurgeOptions
}

// AdminService 承载商品删除、快速更新和批发价管理用例。
type AdminService struct {
	products      ProductRepository
	categories    CategoryRepository
	cardSecrets   CardSecretStockRepository
	orders        OrderHistoryRepository
	transactions  UnitOfWork
	derivedPurger DerivedTierPurger
	purgeOpts     DerivedTierPurgeOptions
}

func NewAdminService(options Options) *AdminService {
	return &AdminService{
		products:      options.Products,
		categories:    options.Categories,
		cardSecrets:   options.CardSecrets,
		orders:        options.Orders,
		transactions:  options.Transactions,
		derivedPurger: options.DerivedPurger,
		purgeOpts:     options.PurgeOpts,
	}
}
