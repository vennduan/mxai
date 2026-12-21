package gormstore

import (
	"fmt"
	"testing"
	"time"

	memberlevelapp "github.com/dujiao-next/internal/modules/memberlevel/application"
	memberlevelcontract "github.com/dujiao-next/internal/modules/memberlevel/contract"
	memberleveldomain "github.com/dujiao-next/internal/modules/memberlevel/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func newMemberLevelStoreTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:memberlevel_store_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&memberleveldomain.MemberLevel{}, &memberleveldomain.MemberLevelPrice{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func createStoreTestLevel(t *testing.T, db *gorm.DB) memberleveldomain.MemberLevel {
	t.Helper()

	level := memberleveldomain.MemberLevel{
		NameJSON:          jsonmap.JSON{"zh-CN": "VIP"},
		Slug:              "vip",
		DiscountRate:      money.FromDecimal(decimal.NewFromInt(90)),
		RechargeThreshold: money.FromDecimal(decimal.NewFromInt(100)),
		SpendThreshold:    money.FromDecimal(decimal.NewFromInt(100)),
		IsDefault:         true,
		SortOrder:         10,
		IsActive:          true,
	}
	if err := db.Create(&level).Error; err != nil {
		t.Fatalf("create level: %v", err)
	}
	return level
}

func TestLevelStoreSoftDeleteHidesLevelFromEveryReadPath(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	level := createStoreTestLevel(t, db)
	store := NewLevelStore(db)

	if err := store.Delete(level.ID); err != nil {
		t.Fatalf("delete level: %v", err)
	}

	if got, err := store.GetByID(level.ID); err != nil || got != nil {
		t.Fatalf("GetByID after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.GetBySlug(level.Slug); err != nil || got != nil {
		t.Fatalf("GetBySlug after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.GetDefault(); err != nil || got != nil {
		t.Fatalf("GetDefault after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.GetActiveBySortOrder(level.SortOrder, 0); err != nil || got != nil {
		t.Fatalf("GetActiveBySortOrder after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.ListAllActive(); err != nil || len(got) != 0 {
		t.Fatalf("ListAllActive after delete = (%v, %v), want empty", got, err)
	}
	if got, total, err := store.List(memberlevelcontract.ListFilter{}); err != nil || total != 0 || len(got) != 0 {
		t.Fatalf("List after delete = (%v, %d, %v), want empty", got, total, err)
	}

	var raw memberleveldomain.MemberLevel
	if err := db.First(&raw, level.ID).Error; err != nil {
		t.Fatalf("load raw deleted level: %v", err)
	}
	if raw.DeletedAt == nil {
		t.Fatal("deleted level must retain a non-nil deleted_at marker")
	}
}

func TestPriceStoreSoftDeleteHidesPriceFromEveryReadPath(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	level := createStoreTestLevel(t, db)
	price := memberleveldomain.MemberLevelPrice{
		MemberLevelID: level.ID,
		ProductID:     100,
		SKUID:         200,
		PriceAmount:   money.FromDecimal(decimal.NewFromInt(8)),
	}
	if err := db.Create(&price).Error; err != nil {
		t.Fatalf("create price: %v", err)
	}
	store := NewPriceStore(db)

	if err := store.DeleteByProduct(price.ProductID); err != nil {
		t.Fatalf("delete prices by product: %v", err)
	}

	if got, err := store.GetByID(price.ID); err != nil || got != nil {
		t.Fatalf("GetByID after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.GetByLevelAndProductAndSKU(level.ID, price.ProductID, price.SKUID); err != nil || got != nil {
		t.Fatalf("GetByLevelAndProductAndSKU after delete = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := store.ListByProduct(price.ProductID); err != nil || len(got) != 0 {
		t.Fatalf("ListByProduct after delete = (%v, %v), want empty", got, err)
	}
	if got, err := store.ListByLevelAndProducts(level.ID, []uint{price.ProductID}); err != nil || len(got) != 0 {
		t.Fatalf("ListByLevelAndProducts after delete = (%v, %v), want empty", got, err)
	}

	var raw memberleveldomain.MemberLevelPrice
	if err := db.First(&raw, price.ID).Error; err != nil {
		t.Fatalf("load raw deleted price: %v", err)
	}
	if raw.DeletedAt == nil {
		t.Fatal("deleted price must retain a non-nil deleted_at marker")
	}
}

// --- 建等级时显式 is_active=false 的落库语义（见 #87 channel/banner 先例）---

// newIsActiveTestLevel 构造一个指定启用状态的会员等级。
func newIsActiveTestLevel(slug string, isActive bool, isDefault bool, sortOrder int) *memberleveldomain.MemberLevel {
	return &memberleveldomain.MemberLevel{
		NameJSON:          jsonmap.JSON{"zh-CN": "VIP"},
		Slug:              slug,
		DiscountRate:      money.FromDecimal(decimal.NewFromInt(90)),
		RechargeThreshold: money.FromDecimal(decimal.NewFromInt(100)),
		SpendThreshold:    money.FromDecimal(decimal.NewFromInt(100)),
		IsDefault:         isDefault,
		SortOrder:         sortOrder,
		IsActive:          isActive,
	}
}

// loadLevelRow 重新查库，读取等级的落库状态（不复用内存对象）。
func loadLevelRow(t *testing.T, db *gorm.DB, id uint) memberleveldomain.MemberLevel {
	t.Helper()

	var row memberleveldomain.MemberLevel
	if err := db.Where("id = ?", id).First(&row).Error; err != nil {
		t.Fatalf("reload level %d from db: %v", id, err)
	}
	return row
}

// 建等级时显式停用：落库必须是 false，内存对象也必须保持 false。
func TestLevelStoreCreateInactivePersistsDisabledState(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	store := NewLevelStore(db)

	level := newIsActiveTestLevel("inactive-at-create", false, false, 10)
	if err := store.Create(level); err != nil {
		t.Fatalf("create inactive level: %v", err)
	}
	if level.IsActive {
		t.Error("in-memory level.IsActive = true after Create, want false")
	}
	if row := loadLevelRow(t, db, level.ID); row.IsActive {
		t.Error("persisted level is_active = true, want false")
	}
}

// 默认语义不回退：建等级时启用要落库 true，且默认等级/激活等级查询照常取到它。
func TestLevelStoreCreateActivePersistsEnabledStateAndStaysActive(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	store := NewLevelStore(db)

	level := newIsActiveTestLevel("active-at-create", true, true, 10)
	if err := store.Create(level); err != nil {
		t.Fatalf("create active level: %v", err)
	}
	if !level.IsActive {
		t.Fatal("in-memory level.IsActive = false after Create, want true")
	}
	if row := loadLevelRow(t, db, level.ID); !row.IsActive {
		t.Fatal("persisted level is_active = false, want true")
	}

	got, err := store.GetDefault()
	if err != nil {
		t.Fatalf("GetDefault: %v", err)
	}
	if got == nil || got.ID != level.ID {
		t.Fatalf("GetDefault = %+v, want level %d", got, level.ID)
	}
	got, err = store.GetActiveBySortOrder(level.SortOrder, 0)
	if err != nil {
		t.Fatalf("GetActiveBySortOrder: %v", err)
	}
	if got == nil || got.ID != level.ID {
		t.Fatalf("GetActiveBySortOrder = %+v, want level %d", got, level.ID)
	}
	all, err := store.ListAllActive()
	if err != nil {
		t.Fatalf("ListAllActive: %v", err)
	}
	if len(all) != 1 || all[0].ID != level.ID {
		t.Fatalf("ListAllActive = %+v, want only level %d", all, level.ID)
	}
}

// 症状级：建等级时停用的等级不得被当成启用等级（默认等级查询不得返回它）。
func TestLevelStoreCreateInactiveIsNotReturnedAsActiveLevel(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	store := NewLevelStore(db)

	level := newIsActiveTestLevel("inactive-not-active", false, true, 10)
	if err := store.Create(level); err != nil {
		t.Fatalf("create inactive level: %v", err)
	}

	got, err := store.GetDefault()
	if err != nil {
		t.Fatalf("GetDefault: %v", err)
	}
	if got != nil {
		t.Fatalf("GetDefault = %+v, want nil for inactive level", got)
	}
	got, err = store.GetActiveBySortOrder(level.SortOrder, 0)
	if err != nil {
		t.Fatalf("GetActiveBySortOrder: %v", err)
	}
	if got != nil {
		t.Fatalf("GetActiveBySortOrder = %+v, want nil for inactive level", got)
	}
	all, err := store.ListAllActive()
	if err != nil {
		t.Fatalf("ListAllActive: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("ListAllActive = %+v, want empty for inactive level", all)
	}
}

// 先建后停用仍照常生效（Update 路径不回退）。
func TestLevelStoreUpdateToInactiveStaysInactive(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	store := NewLevelStore(db)

	level := newIsActiveTestLevel("active-then-inactive", true, true, 10)
	if err := store.Create(level); err != nil {
		t.Fatalf("create active level: %v", err)
	}
	level.IsActive = false
	if err := store.Update(level); err != nil {
		t.Fatalf("update level: %v", err)
	}
	if row := loadLevelRow(t, db, level.ID); row.IsActive {
		t.Fatal("persisted level is_active = true after disabling, want false")
	}
	if got, err := store.GetDefault(); err != nil || got != nil {
		t.Fatalf("GetDefault = (%+v, %v), want (nil, nil)", got, err)
	}
}

// tx 绑定路径：事务内建等级同样要落库 false。
func TestLevelStoreCreateInactiveInsideTransactionPersistsDisabledState(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)

	level := newIsActiveTestLevel("inactive-in-tx", false, false, 10)
	if err := db.Transaction(func(tx *gorm.DB) error {
		return NewLevelStore(tx).Create(level)
	}); err != nil {
		t.Fatalf("create inactive level in transaction: %v", err)
	}
	if level.IsActive {
		t.Error("in-memory level.IsActive = true after tx Create, want false")
	}
	if row := loadLevelRow(t, db, level.ID); row.IsActive {
		t.Error("persisted level is_active = true after tx Create, want false")
	}
}

// 默认语义不变：建等级请求不显式传 is_active（= 不传 false）时，仍应落库 true 且照常参与等级判定。
func TestLevelCreateWithoutExplicitActiveKeepsDefaultEnabled(t *testing.T) {
	db := newMemberLevelStoreTestDB(t)
	store := NewLevelStore(db)
	svc := memberlevelapp.NewService(store, NewPriceStore(db), NewUserStore(db), NewUserPriceStore(db))

	// 与管理端一致：未提交 is_active 时按 true 建档。
	level := newIsActiveTestLevel("default-is-active", true, true, 10)
	if err := svc.CreateLevel(level); err != nil {
		t.Fatalf("create level without explicit is_active: %v", err)
	}
	if !level.IsActive {
		t.Error("in-memory level.IsActive = false, want true (default semantics must not change)")
	}
	if row := loadLevelRow(t, db, level.ID); !row.IsActive {
		t.Error("persisted level is_active = false, want true (default semantics must not change)")
	}

	got, err := store.GetDefault()
	if err != nil {
		t.Fatalf("GetDefault: %v", err)
	}
	if got == nil || got.ID != level.ID {
		t.Fatalf("GetDefault = %+v, want level %d", got, level.ID)
	}
}
