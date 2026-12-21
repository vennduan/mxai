package gormstore_test

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	promotionapp "github.com/dujiao-next/internal/modules/promotion/application"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// newIsActivePromotion 构造一条指定启用状态的活动价。
func newIsActivePromotion(name string, isActive bool) *promotiondomain.Promotion {
	return &promotiondomain.Promotion{
		Name:       name,
		ScopeType:  constants.ScopeTypeProduct,
		ScopeRefID: 1,
		Type:       constants.PromotionTypePercent,
		Value:      money.FromDecimal(decimal.NewFromInt(90)),
		MinAmount:  money.FromDecimal(decimal.Zero),
		IsActive:   isActive,
	}
}

// loadPromotionRow 重新查库，读取活动价的落库状态（不复用内存对象）。
func loadPromotionRow(t *testing.T, db *gorm.DB, id uint) promotiondomain.Promotion {
	t.Helper()

	var row promotiondomain.Promotion
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		t.Fatalf("reload promotion %d from db: %v", id, err)
	}
	return row
}

// 建活动价时显式停用：落库必须是 false，内存对象也必须保持 false。
func TestPromotionCreateInactivePersistsDisabledState(t *testing.T) {
	repo, db := setupPromotionRepositoryTest(t)

	promotion := newIsActivePromotion("inactive-at-create", false)
	if err := repo.Create(promotion); err != nil {
		t.Fatalf("create inactive promotion: %v", err)
	}
	if promotion.IsActive {
		t.Error("in-memory promotion.IsActive = true after Create, want false")
	}
	if row := loadPromotionRow(t, db, promotion.ID); row.IsActive {
		t.Error("persisted promotion is_active = true, want false")
	}
}

// 默认语义不回退：建活动价时启用要落库 true，且照常参与计价。
func TestPromotionCreateActivePersistsEnabledStateAndStillApplies(t *testing.T) {
	repo, db := setupPromotionRepositoryTest(t)

	promotion := newIsActivePromotion("active-at-create", true)
	if err := repo.Create(promotion); err != nil {
		t.Fatalf("create active promotion: %v", err)
	}
	if !promotion.IsActive {
		t.Fatal("in-memory promotion.IsActive = false after Create, want true")
	}
	if row := loadPromotionRow(t, db, promotion.ID); !row.IsActive {
		t.Fatal("persisted promotion is_active = false, want true")
	}

	now := time.Now()
	got, err := repo.GetActiveByProduct(promotion.ScopeRefID, now)
	if err != nil {
		t.Fatalf("GetActiveByProduct: %v", err)
	}
	if got == nil || got.ID != promotion.ID {
		t.Fatalf("GetActiveByProduct = %+v, want promotion %d", got, promotion.ID)
	}
	all, err := repo.GetAllActiveByProduct(promotion.ScopeRefID, now)
	if err != nil {
		t.Fatalf("GetAllActiveByProduct: %v", err)
	}
	if len(all) != 1 || all[0].ID != promotion.ID {
		t.Fatalf("GetAllActiveByProduct = %+v, want only promotion %d", all, promotion.ID)
	}
}

// 症状级：建活动价时停用的活动价不得参与计价。
func TestPromotionCreateInactiveIsNotPickedUpByPricingQueries(t *testing.T) {
	repo, _ := setupPromotionRepositoryTest(t)

	promotion := newIsActivePromotion("inactive-not-priced", false)
	if err := repo.Create(promotion); err != nil {
		t.Fatalf("create inactive promotion: %v", err)
	}

	now := time.Now()
	got, err := repo.GetActiveByProduct(promotion.ScopeRefID, now)
	if err != nil {
		t.Fatalf("GetActiveByProduct: %v", err)
	}
	if got != nil {
		t.Fatalf("GetActiveByProduct = %+v, want nil for inactive promotion", got)
	}
	all, err := repo.GetAllActiveByProduct(promotion.ScopeRefID, now)
	if err != nil {
		t.Fatalf("GetAllActiveByProduct: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("GetAllActiveByProduct = %+v, want empty for inactive promotion", all)
	}
}

// 先建后停用仍照常生效（Update 路径不回退）。
func TestPromotionUpdateToInactiveStaysInactive(t *testing.T) {
	repo, db := setupPromotionRepositoryTest(t)

	promotion := newIsActivePromotion("active-then-inactive", true)
	if err := repo.Create(promotion); err != nil {
		t.Fatalf("create active promotion: %v", err)
	}
	promotion.IsActive = false
	if err := repo.Update(promotion); err != nil {
		t.Fatalf("update promotion: %v", err)
	}
	if row := loadPromotionRow(t, db, promotion.ID); row.IsActive {
		t.Fatal("persisted promotion is_active = true after disabling, want false")
	}
	if got, err := repo.GetActiveByProduct(promotion.ScopeRefID, time.Now()); err != nil || got != nil {
		t.Fatalf("GetActiveByProduct = (%+v, %v), want (nil, nil)", got, err)
	}
}

// tx 绑定路径：事务内建活动价同样要落库 false。
func TestPromotionCreateInactiveInsideTransactionPersistsDisabledState(t *testing.T) {
	repo, db := setupPromotionRepositoryTest(t)

	promotion := newIsActivePromotion("inactive-in-tx", false)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return repo.WithTx(tx).Create(promotion)
	}); err != nil {
		t.Fatalf("create inactive promotion in transaction: %v", err)
	}
	if promotion.IsActive {
		t.Error("in-memory promotion.IsActive = true after tx Create, want false")
	}
	if row := loadPromotionRow(t, db, promotion.ID); row.IsActive {
		t.Error("persisted promotion is_active = true after tx Create, want false")
	}
}

// 默认语义不变：建活动价请求不显式传 is_active（= 不传 false）时，仍应落库 true 且照常参与计价。
func TestPromotionCreateWithoutExplicitActiveKeepsDefaultEnabled(t *testing.T) {
	repo, db := setupPromotionRepositoryTest(t)

	admin := promotionapp.NewAdminService(repo)
	promotion, err := admin.Create(promotionapp.CreatePromotionInput{
		Name:       "default-is-active",
		ScopeRefID: 1,
		Type:       constants.PromotionTypePercent,
		Value:      money.FromDecimal(decimal.NewFromInt(90)),
		// IsActive 缺省：管理端未提交 is_active，走默认 true
	})
	if err != nil {
		t.Fatalf("create promotion without explicit is_active: %v", err)
	}
	if !promotion.IsActive {
		t.Error("in-memory promotion.IsActive = false, want true (default semantics must not change)")
	}
	if row := loadPromotionRow(t, db, promotion.ID); !row.IsActive {
		t.Error("persisted promotion is_active = false, want true (default semantics must not change)")
	}

	got, err := repo.GetActiveByProduct(promotion.ScopeRefID, time.Now())
	if err != nil {
		t.Fatalf("GetActiveByProduct: %v", err)
	}
	if got == nil || got.ID != promotion.ID {
		t.Fatalf("GetActiveByProduct = %+v, want promotion %d", got, promotion.ID)
	}
}
