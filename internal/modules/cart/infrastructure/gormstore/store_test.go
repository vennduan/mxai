package gormstore

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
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

// isCartItemsUniqueViolation 只认 cart_items 上那条 (user_id, product_id, sku_id)
// 唯一索引。这张表钉住判定语义本身：命中 ⇒ true，其它一律 false。
//
// 负分支（不是这条索引的冲突）必须返回 false —— 调用方据此「原样上抛」，
// 不能吞错、也不能误走「复活软删行」分支。
func TestIsCartItemsUniqueViolation(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil 错误",
			err:  nil,
			want: false,
		},
		{
			name: "sqlite 三列齐全",
			err:  errors.New("UNIQUE constraint failed: cart_items.user_id, cart_items.product_id, cart_items.sku_id"),
			want: true,
		},
		{
			name: "sqlite 缺三列之一（只有 user_id / product_id）",
			err:  errors.New("UNIQUE constraint failed: cart_items.user_id, cart_items.product_id"),
			want: false,
		},
		{
			name: "sqlite 三列齐全但没有 UNIQUE 关键字",
			err:  errors.New("constraint failed: cart_items.user_id, cart_items.product_id, cart_items.sku_id"),
			want: false,
		},
		{
			name: "sqlite 撞的是别的表",
			err:  errors.New("UNIQUE constraint failed: cart_items_logs.user_id, cart_items_logs.product_id, cart_items_logs.sku_id"),
			want: false,
		},
		{
			name: "postgres 23505 且带本索引名",
			err:  errors.New(`ERROR: duplicate key value violates unique constraint "idx_cart_user_product_sku" (SQLSTATE 23505)`),
			want: true,
		},
		{
			name: "postgres 23505 但索引名不是本索引",
			err:  errors.New(`ERROR: duplicate key value violates unique constraint "idx_cart_user_email" (SQLSTATE 23505)`),
			want: false,
		},
		{
			name: "postgres 非 23505（外键冲突）",
			err:  errors.New(`ERROR: insert or update on table "cart_items" violates foreign key constraint (SQLSTATE 23503)`),
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isCartItemsUniqueViolation(tc.err); got != tc.want {
				t.Fatalf("isCartItemsUniqueViolation(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// cartRowSnapshot 是 cart_items 一行的快照（只留与「复活写入」相关的字段）。
type cartRowSnapshot struct {
	ID              uint
	UserID          uint
	ProductID       uint
	SKUID           uint
	Quantity        int
	FulfillmentType string
	DeletedAt       *time.Time
	UpdatedAt       time.Time
}

// snapshotCartRows 取 cart_items 全量物理行（含软删行）的快照。
func snapshotCartRows(t *testing.T, db *gorm.DB) []cartRowSnapshot {
	t.Helper()
	var rows []domain.Item
	if err := db.Unscoped().Order("id asc").Find(&rows).Error; err != nil {
		t.Fatalf("snapshot cart rows failed: %v", err)
	}
	out := make([]cartRowSnapshot, 0, len(rows))
	for _, r := range rows {
		out = append(out, cartRowSnapshot{
			ID:              r.ID,
			UserID:          r.UserID,
			ProductID:       r.ProductID,
			SKUID:           r.SKUID,
			Quantity:        r.Quantity,
			FulfillmentType: r.FulfillmentType,
			DeletedAt:       r.DeletedAt,
			UpdatedAt:       r.UpdatedAt,
		})
	}
	return out
}

// TestStoreUpsertRethrowsNonUniqueErrors 钉住 Upsert 的负分支：
// Create 失败且错误**不是** cart_items 上那条 (user_id, product_id, sku_id)
// 唯一索引时，Upsert 必须
//  1. 原样上抛原始错误（不是包装后的别的错，也不是 nil）；
//  2. 不发生任何复活写入（表内容与调用前逐字段一致）。
//
// 两种错误各造一个：
//   - 撞到**另一条**唯一索引（cart_items.quantity）⇒ 错误文本里没有那三列；
//   - 触发器主动报错（非唯一约束）⇒ 错误文本里连 UNIQUE 都没有。
func TestStoreUpsertRethrowsNonUniqueErrors(t *testing.T) {
	cases := []struct {
		name string
		// prepare 在被测行写入前制造出「非本索引」的失败原因。
		prepare func(t *testing.T, db *gorm.DB)
		// seed 落前置数据（走 db.Create，不经过被测路径）。
		seed func(t *testing.T, db *gorm.DB, now time.Time)
		// offending 构造出必然触发该失败的商品项。
		offending func(now time.Time) *domain.Item
		// wantErrIn 期望错误文本里出现的片段（用来确认造出来的确实是那种错）。
		wantErrIn string
	}{
		{
			name: "撞到另一条唯一索引（quantity）",
			prepare: func(t *testing.T, db *gorm.DB) {
				t.Helper()
				if err := db.Exec("CREATE UNIQUE INDEX idx_cart_quantity_unique ON cart_items(quantity)").Error; err != nil {
					t.Fatalf("create extra unique index failed: %v", err)
				}
			},
			seed: func(t *testing.T, db *gorm.DB, now time.Time) {
				t.Helper()
				// 占位行：quantity=5，好让下面那次插入撞到 quantity 这条唯一索引。
				seed := &domain.Item{
					UserID:          50001,
					ProductID:       901,
					SKUID:           1,
					Quantity:        5,
					FulfillmentType: "manual",
					CreatedAt:       now,
					UpdatedAt:       now,
				}
				if err := db.Create(seed).Error; err != nil {
					t.Fatalf("seed cart row failed: %v", err)
				}
			},
			offending: func(now time.Time) *domain.Item {
				return &domain.Item{
					UserID:          50001,
					ProductID:       902,
					SKUID:           1,
					Quantity:        5,
					FulfillmentType: "manual",
					CreatedAt:       now,
					UpdatedAt:       now,
				}
			},
			wantErrIn: "cart_items.quantity",
		},
		{
			name: "触发器报错（非唯一约束）",
			prepare: func(t *testing.T, db *gorm.DB) {
				t.Helper()
				if err := db.Exec("CREATE TRIGGER trg_cart_item_qty_guard BEFORE INSERT ON cart_items WHEN NEW.quantity < 0 BEGIN SELECT RAISE(ABORT, 'cart_items: quantity must not be negative'); END").Error; err != nil {
					t.Fatalf("create trigger failed: %v", err)
				}
			},
			seed: func(t *testing.T, db *gorm.DB, now time.Time) {
				t.Helper()
				// 前置软删行：与被测项同一 (user_id, product_id, sku_id)。
				// 一旦实现错误地在这条路径上「复活软删行」，这一行会被改写 → 快照比对能抓到。
				deletedAt := now
				seed := &domain.Item{
					UserID:          50002,
					ProductID:       903,
					SKUID:           1,
					Quantity:        5,
					FulfillmentType: "manual",
					CreatedAt:       now,
					UpdatedAt:       now,
					DeletedAt:       &deletedAt,
				}
				if err := db.Create(seed).Error; err != nil {
					t.Fatalf("seed soft-deleted cart row failed: %v", err)
				}
			},
			offending: func(now time.Time) *domain.Item {
				return &domain.Item{
					UserID:          50002,
					ProductID:       903,
					SKUID:           1,
					Quantity:        -1,
					FulfillmentType: "manual",
					CreatedAt:       now,
					UpdatedAt:       now,
				}
			},
			wantErrIn: "quantity must not be negative",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, db := setupCartRepositoryTest(t)
			now := time.Now()
			tc.prepare(t, db)
			tc.seed(t, db, now)

			before := snapshotCartRows(t, db)

			item := tc.offending(now)
			err := repo.Upsert(item)
			if err == nil {
				t.Fatalf("Upsert must rethrow the original error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErrIn) {
				t.Fatalf("error should be the original one (contains %q), got %q", tc.wantErrIn, err.Error())
			}
			// 该错误确实不属于 cart_items 上那条唯一索引 ⇒ 判定必须为负。
			if isCartItemsUniqueViolation(err) {
				t.Fatalf("error %q must not be recognized as the cart_items unique index violation", err.Error())
			}
			// 原样上抛：错误文本必须与底层 Create 的原始错误文本逐字一致（没被包装）。
			probe := *item
			probe.ID = 0
			rawErr := db.Create(&probe).Error
			if rawErr == nil {
				t.Fatalf("probe create should fail the same way, got nil")
			}
			if err.Error() != rawErr.Error() {
				t.Fatalf("Upsert must rethrow the original error verbatim\n got: %q\nwant: %q", err.Error(), rawErr.Error())
			}
			// 不发生任何复活写入：表内容（含软删行、updated_at）与调用前完全一致。
			after := snapshotCartRows(t, db)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("no write must happen on the negative branch\nbefore: %+v\nafter:  %+v", before, after)
			}
		})
	}
}
