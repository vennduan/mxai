package gormstore

import (
	"errors"
	"strings"

	"github.com/dujiao-next/internal/modules/cart/contract"
	"github.com/dujiao-next/internal/modules/cart/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"gorm.io/gorm"
)

// Store 是 Cart 的 GORM 持久化适配器。
type Store struct {
	db *gorm.DB
}

var _ contract.Repository = (*Store)(nil)

type itemRecord struct {
	domain.Item `gorm:"embedded"`
	Product     *productdomain.Product    `gorm:"foreignKey:ProductID"`
	SKU         *productdomain.ProductSKU `gorm:"foreignKey:SKUID"`
}

func (itemRecord) TableName() string { return "cart_items" }

// New 创建购物车持久化适配器。
func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

// WithTx 绑定事务
func (r *Store) WithTx(tx *gorm.DB) *Store {
	if tx == nil {
		return r
	}
	return &Store{db: tx}
}

// ListByUser 获取用户购物车项
func (r *Store) ListByUser(userID uint) ([]contract.StoredItem, error) {
	var records []itemRecord
	if err := r.db.
		Preload("Product", "deleted_at IS NULL").
		Preload("SKU", "deleted_at IS NULL").
		Where("cart_items.user_id = ? AND cart_items.deleted_at IS NULL", userID).
		Order("updated_at desc").
		Find(&records).Error; err != nil {
		return nil, err
	}
	items := make([]contract.StoredItem, 0, len(records))
	for index := range records {
		record := &records[index]
		items = append(items, contract.StoredItem{
			Item:    record.Item,
			Product: record.Product,
			SKU:     record.SKU,
		})
	}
	return items, nil
}

// cartItemsUniqueIndexName 是 cart_items 上 (user_id, product_id, sku_id) 唯一索引的名字。
// 该索引不含 deleted_at，软删行仍占着唯一键。
const cartItemsUniqueIndexName = "idx_cart_user_product_sku"

// isCartItemsUniqueViolation 判断 err 是否为 cart_items 上那条
// (user_id, product_id, sku_id) 唯一索引的冲突。
//
// 判据按数据库各自的错误形态取：
//   - SQLite: `UNIQUE constraint failed: cart_items.user_id, cart_items.product_id, cart_items.sku_id`
//   - PostgreSQL: `duplicate key value violates unique constraint "idx_cart_user_product_sku" (SQLSTATE 23505)`
//
// 只有命中这条索引才允许走「复活软删行」分支；其它唯一键或其它错误照旧上抛，
// 不能把真实错误吞掉。
func isCartItemsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") &&
		strings.Contains(msg, "cart_items.user_id") &&
		strings.Contains(msg, "cart_items.product_id") &&
		strings.Contains(msg, "cart_items.sku_id") {
		return true
	}
	return strings.Contains(msg, "23505") && strings.Contains(msg, cartItemsUniqueIndexName)
}

// Upsert 添加或更新购物车项
//
// 软删 + 不含 deleted_at 的唯一索引 = 「删掉后再加购同一商品」会撞唯一键。
// 因此这里在 Create 失败且确认是这条唯一索引的冲突时，复活那条软删行，
// 而不是把错误抛给上层（表现为加购 500 且持续失败）。
func (r *Store) Upsert(item *domain.Item) error {
	if item == nil {
		return nil
	}
	var existing domain.Item
	err := r.db.Where("user_id = ? AND product_id = ? AND sku_id = ? AND deleted_at IS NULL", item.UserID, item.ProductID, item.SKUID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		createErr := r.db.Create(item).Error
		if createErr == nil {
			return nil
		}
		if !isCartItemsUniqueViolation(createErr) {
			return createErr
		}
		// 该 (user_id, product_id, sku_id) 已存在软删行：复活它而不是新建。
		revived, reviveErr := r.reviveSoftDeleted(item)
		if reviveErr != nil {
			return reviveErr
		}
		if !revived {
			// 找不到对应的软删行（例如并发下冲突行其实是活动行）：把原始唯一冲突错误上抛。
			return createErr
		}
		return nil
	}
	if err != nil {
		return err
	}
	updates := map[string]interface{}{
		"sku_id":           item.SKUID,
		"quantity":         item.Quantity,
		"fulfillment_type": item.FulfillmentType,
		"updated_at":       item.UpdatedAt,
	}
	return r.db.Model(&existing).Updates(updates).Error
}

// reviveSoftDeleted 复活该用户该商品该 SKU 的那条软删行：deleted_at 置 NULL，
// 数量/交付类型更新为本次请求的值。只按 (user_id, product_id, sku_id) 定位，
// 不会误伤别的行。找不到软删行时返回 (false, nil)，由调用方上抛原始冲突错误。
func (r *Store) reviveSoftDeleted(item *domain.Item) (bool, error) {
	var deleted domain.Item
	err := r.db.Unscoped().
		Where("user_id = ? AND product_id = ? AND sku_id = ? AND deleted_at IS NOT NULL", item.UserID, item.ProductID, item.SKUID).
		First(&deleted).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	updates := map[string]interface{}{
		"deleted_at":       nil,
		"quantity":         item.Quantity,
		"fulfillment_type": item.FulfillmentType,
		"updated_at":       item.UpdatedAt,
	}
	if err := r.db.Unscoped().Model(&domain.Item{}).Where("id = ?", deleted.ID).Updates(updates).Error; err != nil {
		return false, err
	}
	item.ID = deleted.ID
	return true, nil
}

// DeleteByProduct 删除指定商品的所有购物车项
func (r *Store) DeleteByProduct(productID uint) error {
	return r.softDelete(r.db.Where("product_id = ? AND deleted_at IS NULL", productID))
}

// DeleteByUserAndProduct 删除购物车项
func (r *Store) DeleteByUserAndProduct(userID, productID uint) error {
	return r.softDelete(r.db.Where("user_id = ? AND product_id = ? AND deleted_at IS NULL", userID, productID))
}

// DeleteByUserProductSKU 按用户+商品+SKU删除购物车项
func (r *Store) DeleteByUserProductSKU(userID, productID, skuID uint) error {
	if skuID == 0 {
		return r.DeleteByUserAndProduct(userID, productID)
	}
	return r.softDelete(r.db.Where("user_id = ? AND product_id = ? AND sku_id = ? AND deleted_at IS NULL", userID, productID, skuID))
}

// ClearByUser 清空购物车
func (r *Store) ClearByUser(userID uint) error {
	return r.softDelete(r.db.Where("user_id = ? AND deleted_at IS NULL", userID))
}

func (r *Store) softDelete(query *gorm.DB) error {
	return query.Model(&domain.Item{}).Update("deleted_at", r.db.NowFunc()).Error
}
