package application

import (
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/shared/money"
)

// ItemDetail 购物车项详情。
type ItemDetail struct {
	ProductID       uint
	SKUID           uint
	Quantity        int
	FulfillmentType string
	UnitPrice       money.Amount
	OriginalPrice   money.Amount
	Currency        string
	Product         *productdomain.Product
	SKU             *productdomain.ProductSKU
}

// UpsertItemInput 购物车更新输入。
type UpsertItemInput struct {
	UserID          uint
	ProductID       uint
	SKUID           uint
	Quantity        int
	FulfillmentType string
}

// MergeItemInput 单条待合并条目（来自登录前游客 localStorage 购物车）。
type MergeItemInput struct {
	ProductID uint
	SKUID     uint
	Quantity  int
}

// MergeItemsInput 合并本地购物车到服务端购物车的输入。
type MergeItemsInput struct {
	UserID uint
	Items  []MergeItemInput
}

// 合并结果状态
const (
	MergeStatusMerged  = "merged"
	MergeStatusSkipped = "skipped"
)

// 合并结果跳过原因
const (
	MergeReasonInvalidItem         = "invalid_item"
	MergeReasonProductUnavailable  = "product_unavailable"
	MergeReasonSKURequired         = "sku_required"
	MergeReasonSKUInvalid          = "sku_invalid"
	MergeReasonFulfillmentInvalid  = "fulfillment_invalid"
	MergeReasonStockInsufficient   = "stock_insufficient"
	MergeReasonMinPurchaseNotMet   = "min_purchase_not_met"
	MergeReasonMaxPurchaseExceeded = "max_purchase_exceeded"
)

// MergeItemResult 单条合并结果。Quantity 为合并后该 SKU 在服务端购物车的最终数量。
type MergeItemResult struct {
	ProductID uint
	SKUID     uint
	Status    string
	Reason    string
	Quantity  int
}
