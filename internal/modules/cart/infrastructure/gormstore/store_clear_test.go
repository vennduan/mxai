package gormstore

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/cart/domain"
)

// ClearByUser 是「下单成功后清空 / 用户主动清空购物车」的持久化落点
// （internal/modules/cart/application/service.go Clear → repo.ClearByUser）。
// PR #106（item 572）之前没有任何测试覆盖它，item 892 补齐。
//
// 钉住的具体行为：
//   - 只清当前用户的购物车行，别的用户不受影响；
//   - 软删除（deleted_at 落库），物理行仍在，便于审计/回溯；
//   - ClearByUser 之后 ListByUser 不再返回任何条目（重新拉取也不会「复活」）。
func TestStoreClearByUserOnlySoftDeletesThatUsersRows(t *testing.T) {
	repo, db := setupCartRepositoryTest(t)
	now := time.Now()

	seed := func(userID, productID, skuID uint, qty int) *domain.Item {
		item := &domain.Item{
			UserID:          userID,
			ProductID:       productID,
			SKUID:           skuID,
			Quantity:        qty,
			FulfillmentType: "manual",
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := repo.Upsert(item); err != nil {
			t.Fatalf("seed cart item (user=%d product=%d sku=%d) failed: %v", userID, productID, skuID, err)
		}
		return item
	}

	// 目标用户两个 SKU 的条目，另一个用户一条（验证不被误删）。
	target1 := seed(20001, 700, 1, 2)
	target2 := seed(20001, 701, 0, 1)
	other := seed(20002, 700, 1, 5)

	if err := repo.ClearByUser(20001); err != nil {
		t.Fatalf("ClearByUser failed: %v", err)
	}

	// 清空后按用户重新拉取：必须为空。
	cleared, err := repo.ListByUser(20001)
	if err != nil {
		t.Fatalf("ListByUser after clear failed: %v", err)
	}
	if len(cleared) != 0 {
		t.Fatalf("user 20001 cart should be empty after ClearByUser, got %d rows", len(cleared))
	}

	// 其他用户的购物车不受影响。
	others, err := repo.ListByUser(20002)
	if err != nil {
		t.Fatalf("ListByUser(other) failed: %v", err)
	}
	if len(others) != 1 {
		t.Fatalf("user 20002 cart should keep 1 row, got %d", len(others))
	}
	if others[0].Item.ProductID != 700 || others[0].Item.SKUID != 1 || others[0].Item.Quantity != 5 {
		t.Fatalf("user 20002 row was altered: %+v", others[0].Item)
	}

	// deleted_at 落库（软删），且只落在目标用户的行上。
	for _, item := range []*domain.Item{target1, target2} {
		var row domain.Item
		if err := db.Where("id = ?", item.ID).First(&row).Error; err != nil {
			t.Fatalf("load cleared row %d failed: %v", item.ID, err)
		}
		if row.DeletedAt == nil {
			t.Fatalf("row %d of user 20001 must be soft-deleted (deleted_at set)", item.ID)
		}
	}
	var otherRow domain.Item
	if err := db.Where("id = ?", other.ID).First(&otherRow).Error; err != nil {
		t.Fatalf("load other row failed: %v", err)
	}
	if otherRow.DeletedAt != nil {
		t.Fatalf("row %d of user 20002 must not be deleted", other.ID)
	}

	// 物理行仍在（软删而非物理删），且目标用户可见行数为 0。
	var physical int64
	if err := db.Model(&domain.Item{}).Where("user_id = ?", 20001).Count(&physical).Error; err != nil {
		t.Fatalf("count physical rows failed: %v", err)
	}
	if physical != 2 {
		t.Fatalf("ClearByUser should soft-delete, want 2 physical rows kept, got %d", physical)
	}
	var visible int64
	if err := db.Model(&domain.Item{}).Where("user_id = ? AND deleted_at IS NULL", 20001).Count(&visible).Error; err != nil {
		t.Fatalf("count visible rows failed: %v", err)
	}
	if visible != 0 {
		t.Fatalf("visible rows for user 20001 should be 0, got %d", visible)
	}
}

// 没有条目的用户清空不应报错（幂等），避免下单成功后清空因空购物车报 500。
func TestStoreClearByUserIsIdempotentForEmptyCart(t *testing.T) {
	repo, _ := setupCartRepositoryTest(t)

	if err := repo.ClearByUser(30001); err != nil {
		t.Fatalf("ClearByUser on empty cart should not error, got %v", err)
	}
	if err := repo.ClearByUser(30001); err != nil {
		t.Fatalf("second ClearByUser should still not error, got %v", err)
	}
}
