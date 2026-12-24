package gormstore

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/cart/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupCartRepositoryTest(t *testing.T) (*Store, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:cart_repository_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&productdomain.Product{}, &productdomain.ProductSKU{}, &domain.Item{}); err != nil {
		t.Fatalf("migrate cart item failed: %v", err)
	}
	return New(db), db
}

func TestStoreListByUserLoadsProductAndSKUAndHidesDeletedItems(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()
	product := productdomain.Product{
		ID:              888,
		CategoryID:      1,
		Slug:            "cart-product",
		TitleJSON:       jsonmap.JSON{"zh-CN": "购物车商品"},
		FulfillmentType: "manual",
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	sku := productdomain.ProductSKU{
		ID:        101,
		ProductID: product.ID,
		SKUCode:   "CART-SKU",
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku failed: %v", err)
	}
	item := &domain.Item{
		UserID:          10001,
		ProductID:       product.ID,
		SKUID:           sku.ID,
		Quantity:        2,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := repo.Upsert(item); err != nil {
		t.Fatalf("upsert item failed: %v", err)
	}

	items, err := repo.ListByUser(item.UserID)
	if err != nil {
		t.Fatalf("list cart items failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("cart items want 1 got %d", len(items))
	}
	if items[0].Product == nil || items[0].Product.ID != product.ID {
		t.Fatalf("product association was not loaded: %#v", items[0].Product)
	}
	if items[0].SKU == nil || items[0].SKU.ID != sku.ID {
		t.Fatalf("sku association was not loaded: %#v", items[0].SKU)
	}

	if err := repo.DeleteByUserProductSKU(item.UserID, item.ProductID, item.SKUID); err != nil {
		t.Fatalf("delete item failed: %v", err)
	}
	items, err = repo.ListByUser(item.UserID)
	if err != nil {
		t.Fatalf("list after delete failed: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("deleted cart item must be hidden, got %d rows", len(items))
	}
	var deleted domain.Item
	if err := db.Where("id = ?", item.ID).First(&deleted).Error; err != nil {
		t.Fatalf("load deleted row failed: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Fatal("deleted_at was not persisted")
	}
}

func TestCartRepositoryUpsertUsesProductAndSKUDimension(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()

	first := &domain.Item{
		UserID:          10001,
		ProductID:       888,
		SKUID:           101,
		Quantity:        1,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	second := &domain.Item{
		UserID:          10001,
		ProductID:       888,
		SKUID:           102,
		Quantity:        2,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := repo.Upsert(first); err != nil {
		t.Fatalf("upsert first sku failed: %v", err)
	}
	if err := repo.Upsert(second); err != nil {
		t.Fatalf("upsert second sku failed: %v", err)
	}

	var count int64
	if err := db.Model(&domain.Item{}).
		Where("user_id = ? AND product_id = ? AND deleted_at IS NULL", first.UserID, first.ProductID).
		Count(&count).Error; err != nil {
		t.Fatalf("count cart items failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("cart rows want 2 got %d", count)
	}

	first.Quantity = 5
	first.UpdatedAt = now.Add(time.Minute)
	if err := repo.Upsert(first); err != nil {
		t.Fatalf("update first sku failed: %v", err)
	}

	var gotFirst domain.Item
	if err := db.Where("user_id = ? AND product_id = ? AND sku_id = ?", first.UserID, first.ProductID, first.SKUID).First(&gotFirst).Error; err != nil {
		t.Fatalf("query first sku row failed: %v", err)
	}
	if gotFirst.Quantity != 5 {
		t.Fatalf("first sku quantity want 5 got %d", gotFirst.Quantity)
	}

	var gotSecond domain.Item
	if err := db.Where("user_id = ? AND product_id = ? AND sku_id = ?", second.UserID, second.ProductID, second.SKUID).First(&gotSecond).Error; err != nil {
		t.Fatalf("query second sku row failed: %v", err)
	}
	if gotSecond.Quantity != 2 {
		t.Fatalf("second sku quantity should keep 2 got %d", gotSecond.Quantity)
	}
}

// cart_items 上有一条 (user_id, product_id, sku_id) 唯一索引（不含 deleted_at），
// 而删除是软删（物理行仍在）。于是「删掉后再加购同一商品」会：
//
//	Upsert 只查 deleted_at IS NULL → 查不到 → Create → 撞上那条软删行占着的唯一键
//	⇒ 加购报 500，且该用户在该商品上后续任何加购都持续失败。
//
// 修复方式：Create 失败且确认是这条唯一索引的冲突时，复活那条软删行。
func TestStoreUpsertRevivesSoftDeletedRowAfterDelete(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()

	first := &domain.Item{
		UserID:          40001,
		ProductID:       900,
		SKUID:           1,
		Quantity:        2,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := repo.Upsert(first); err != nil {
		t.Fatalf("first upsert failed: %v", err)
	}
	if err := repo.DeleteByUserProductSKU(first.UserID, first.ProductID, first.SKUID); err != nil {
		t.Fatalf("delete cart item failed: %v", err)
	}

	// 软删后物理行仍在，唯一键仍被占着。
	var physical int64
	if err := db.Model(&domain.Item{}).Unscoped().
		Where("user_id = ? AND product_id = ? AND sku_id = ?", first.UserID, first.ProductID, first.SKUID).
		Count(&physical).Error; err != nil {
		t.Fatalf("count physical rows failed: %v", err)
	}
	if physical != 1 {
		t.Fatalf("expected 1 physical row kept after soft delete, got %d", physical)
	}

	again := &domain.Item{
		UserID:          40001,
		ProductID:       900,
		SKUID:           1,
		Quantity:        3,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now.Add(time.Minute),
	}
	if err := repo.Upsert(again); err != nil {
		t.Fatalf("re-add same product after delete should succeed, got %v", err)
	}

	// 复活后的行：deleted_at IS NULL、数量为本次请求的值。
	items, err := repo.ListByUser(again.UserID)
	if err != nil {
		t.Fatalf("list cart items failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("cart items want 1 got %d", len(items))
	}
	if items[0].Quantity != 3 {
		t.Fatalf("quantity want 3 got %d", items[0].Quantity)
	}

	var row domain.Item
	if err := db.Unscoped().Where("id = ?", items[0].ID).First(&row).Error; err != nil {
		t.Fatalf("load revived row failed: %v", err)
	}
	if row.DeletedAt != nil {
		t.Fatalf("revived row must have deleted_at IS NULL, got %v", row.DeletedAt)
	}
	if row.Quantity != 3 {
		t.Fatalf("revived row quantity want 3 got %d", row.Quantity)
	}

	// 复活而不是新建：物理行仍然只有一条。
	var after int64
	if err := db.Model(&domain.Item{}).Unscoped().
		Where("user_id = ? AND product_id = ? AND sku_id = ?", again.UserID, again.ProductID, again.SKUID).
		Count(&after).Error; err != nil {
		t.Fatalf("count physical rows after revive failed: %v", err)
	}
	if after != 1 {
		t.Fatalf("revive must reuse the soft-deleted row, want 1 physical row got %d", after)
	}
}

// TestStoreUpsertRevivesSoftDeletedRowAfterClear 清空购物车后再把同一商品加回，
// 与「删除后再加购」是同一条 UNIQUE 冲突路径（ClearByUser 同样是软删）。
func TestStoreUpsertRevivesSoftDeletedRowAfterClear(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()

	first := &domain.Item{
		UserID:          40002,
		ProductID:       901,
		SKUID:           0,
		Quantity:        1,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := repo.Upsert(first); err != nil {
		t.Fatalf("first upsert failed: %v", err)
	}
	if err := repo.ClearByUser(first.UserID); err != nil {
		t.Fatalf("clear cart failed: %v", err)
	}

	again := &domain.Item{
		UserID:          40002,
		ProductID:       901,
		SKUID:           0,
		Quantity:        4,
		FulfillmentType: "manual",
		CreatedAt:       now,
		UpdatedAt:       now.Add(time.Minute),
	}
	if err := repo.Upsert(again); err != nil {
		t.Fatalf("re-add same product after clear should succeed, got %v", err)
	}

	items, err := repo.ListByUser(again.UserID)
	if err != nil {
		t.Fatalf("list cart items failed: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("cart items want 1 got %d", len(items))
	}
	if items[0].Quantity != 4 {
		t.Fatalf("quantity want 4 got %d", items[0].Quantity)
	}
	var row domain.Item
	if err := db.Unscoped().Where("id = ?", items[0].ID).First(&row).Error; err != nil {
		t.Fatalf("load revived row failed: %v", err)
	}
	if row.DeletedAt != nil {
		t.Fatalf("revived row must have deleted_at IS NULL, got %v", row.DeletedAt)
	}
}

// TestStoreUpsertDoesNotTouchOtherUsersSoftDeletedRows 复活分支只影响
// 该用户 + 该商品 + 该 SKU 那一行，别的用户的行不能被误伤。
func TestStoreUpsertDoesNotTouchOtherUsersSoftDeletedRows(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()

	mine := &domain.Item{UserID: 40003, ProductID: 902, SKUID: 1, Quantity: 1, FulfillmentType: "manual", CreatedAt: now, UpdatedAt: now}
	other := &domain.Item{UserID: 40004, ProductID: 902, SKUID: 1, Quantity: 1, FulfillmentType: "manual", CreatedAt: now, UpdatedAt: now}
	if err := repo.Upsert(mine); err != nil {
		t.Fatalf("upsert mine failed: %v", err)
	}
	if err := repo.Upsert(other); err != nil {
		t.Fatalf("upsert other failed: %v", err)
	}
	if err := repo.DeleteByUserProductSKU(mine.UserID, mine.ProductID, mine.SKUID); err != nil {
		t.Fatalf("delete mine failed: %v", err)
	}

	again := &domain.Item{UserID: 40003, ProductID: 902, SKUID: 1, Quantity: 2, FulfillmentType: "manual", CreatedAt: now, UpdatedAt: now}
	if err := repo.Upsert(again); err != nil {
		t.Fatalf("re-add should succeed, got %v", err)
	}

	var otherRow domain.Item
	if err := db.Unscoped().Where("id = ?", other.ID).First(&otherRow).Error; err != nil {
		t.Fatalf("load other row failed: %v", err)
	}
	if otherRow.DeletedAt != nil {
		t.Fatalf("other user's row must stay untouched, deleted_at = %v", otherRow.DeletedAt)
	}
	if otherRow.Quantity != 1 {
		t.Fatalf("other user's row quantity must stay 1, got %d", otherRow.Quantity)
	}
}
