package gormstore_test

import (
	"errors"
	"testing"

	"github.com/dujiao-next/internal/constants"
	couponapp "github.com/dujiao-next/internal/modules/coupon/application"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	"github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// newIsActiveCoupon 构造一张指定启用状态的券。
func newIsActiveCoupon(code string, isActive bool) *coupondomain.Coupon {
	return &coupondomain.Coupon{
		Code:        code,
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.NewFromInt(10)),
		MinAmount:   money.FromDecimal(decimal.Zero),
		MaxDiscount: money.FromDecimal(decimal.Zero),
		ScopeType:   constants.ScopeTypeProduct,
		ScopeRefIDs: "[1]",
		IsActive:    isActive,
	}
}

// loadCouponRow 重新查库，读取券的落库状态（不复用内存对象）。
func loadCouponRow(t *testing.T, db *gorm.DB, id uint) coupondomain.Coupon {
	t.Helper()

	var row coupondomain.Coupon
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		t.Fatalf("reload coupon %d from db: %v", id, err)
	}
	return row
}

// applyCoupon 用券应用服务走一遍可用性闸门。
func applyCoupon(t *testing.T, db *gorm.DB, store *gormstore.Store, code string) (money.Amount, *coupondomain.Coupon, error) {
	t.Helper()

	svc := couponapp.NewService(store, gormstore.NewUsageStore(db))
	return svc.ApplyCoupon(
		money.FromDecimal(decimal.NewFromInt(100)),
		code,
		0,
		[]couponcontract.EligibilityItem{{
			ProductID:  1,
			SKUID:      11,
			Quantity:   1,
			TotalPrice: money.FromDecimal(decimal.NewFromInt(100)),
		}},
		false,
		0,
	)
}

// 建券时显式停用：落库必须是 false，内存对象也必须保持 false。
func TestCouponCreateInactivePersistsDisabledState(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	coupon := newIsActiveCoupon("INACTIVE_AT_CREATE", false)
	if err := store.Create(coupon); err != nil {
		t.Fatalf("create inactive coupon: %v", err)
	}
	if coupon.IsActive {
		t.Error("in-memory coupon.IsActive = true after Create, want false")
	}
	if row := loadCouponRow(t, db, coupon.ID); row.IsActive {
		t.Error("persisted coupon is_active = true, want false")
	}
}

// 默认语义不回退：建券时启用要落库 true，且结算时照常抵扣。
func TestCouponCreateActivePersistsEnabledStateAndStaysUsable(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	coupon := newIsActiveCoupon("ACTIVE_AT_CREATE", true)
	if err := store.Create(coupon); err != nil {
		t.Fatalf("create active coupon: %v", err)
	}
	if !coupon.IsActive {
		t.Fatal("in-memory coupon.IsActive = false after Create, want true")
	}
	if row := loadCouponRow(t, db, coupon.ID); !row.IsActive {
		t.Fatal("persisted coupon is_active = false, want true")
	}

	discount, applied, err := applyCoupon(t, db, store, coupon.Code)
	if err != nil {
		t.Fatalf("ApplyCoupon on active coupon: %v", err)
	}
	if applied == nil || !applied.IsActive {
		t.Fatalf("applied coupon = %+v, want an enabled coupon", applied)
	}
	if discount.Decimal.Cmp(decimal.NewFromInt(10)) != 0 {
		t.Fatalf("discount = %s, want 10", discount.Decimal.String())
	}
}

// 症状级：建券时停用的券在结算里必须被判为不可用（ErrInactive）。
func TestCouponCreateInactiveIsRejectedByApplyCoupon(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	coupon := newIsActiveCoupon("INACTIVE_NOT_USABLE", false)
	if err := store.Create(coupon); err != nil {
		t.Fatalf("create inactive coupon: %v", err)
	}

	if _, _, err := applyCoupon(t, db, store, coupon.Code); !errors.Is(err, couponcontract.ErrInactive) {
		t.Fatalf("ApplyCoupon error = %v, want ErrInactive", err)
	}
}

// 先建后停用仍照常生效（Update 路径不回退）。
func TestCouponUpdateToInactiveStaysInactive(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	coupon := newIsActiveCoupon("ACTIVE_THEN_INACTIVE", true)
	if err := store.Create(coupon); err != nil {
		t.Fatalf("create active coupon: %v", err)
	}
	coupon.IsActive = false
	if err := store.Update(coupon); err != nil {
		t.Fatalf("update coupon: %v", err)
	}
	if row := loadCouponRow(t, db, coupon.ID); row.IsActive {
		t.Fatal("persisted coupon is_active = true after disabling, want false")
	}
	if _, _, err := applyCoupon(t, db, store, coupon.Code); !errors.Is(err, couponcontract.ErrInactive) {
		t.Fatalf("ApplyCoupon error = %v, want ErrInactive", err)
	}
}

// tx 绑定路径：事务内建券同样要落库 false。
func TestCouponCreateInactiveInsideTransactionPersistsDisabledState(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	coupon := newIsActiveCoupon("INACTIVE_IN_TX", false)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return store.WithTx(tx).Create(coupon)
	}); err != nil {
		t.Fatalf("create inactive coupon in transaction: %v", err)
	}
	if coupon.IsActive {
		t.Error("in-memory coupon.IsActive = true after tx Create, want false")
	}
	if row := loadCouponRow(t, db, coupon.ID); row.IsActive {
		t.Error("persisted coupon is_active = true after tx Create, want false")
	}
}

// 默认语义不变：建券请求不显式传 is_active（= 不传 false）时，仍应落库 true 且照常抵扣。
func TestCouponCreateWithoutExplicitActiveKeepsDefaultEnabled(t *testing.T) {
	db := newCouponStoreTestDB(t)
	store := gormstore.New(db)

	admin := couponapp.NewAdminService(store)
	coupon, err := admin.Create(couponapp.CreateCouponInput{
		Code:        "DEFAULT_IS_ACTIVE",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.NewFromInt(10)),
		ScopeRefIDs: []uint{1},
		// IsActive 缺省：管理端未提交 is_active，走默认 true
	})
	if err != nil {
		t.Fatalf("create coupon without explicit is_active: %v", err)
	}
	if !coupon.IsActive {
		t.Error("in-memory coupon.IsActive = false, want true (default semantics must not change)")
	}
	if row := loadCouponRow(t, db, coupon.ID); !row.IsActive {
		t.Error("persisted coupon is_active = false, want true (default semantics must not change)")
	}

	discount, applied, err := applyCoupon(t, db, store, coupon.Code)
	if err != nil {
		t.Fatalf("ApplyCoupon on default-enabled coupon: %v", err)
	}
	if applied == nil || !applied.IsActive {
		t.Fatalf("applied coupon = %+v, want an enabled coupon", applied)
	}
	if discount.Decimal.Cmp(decimal.NewFromInt(10)) != 0 {
		t.Fatalf("discount = %s, want 10", discount.Decimal.String())
	}
}
