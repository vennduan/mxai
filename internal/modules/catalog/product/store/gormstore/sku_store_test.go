package gormstore

import (
	"fmt"
	"testing"
	"time"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func setupSKUStoreTest(t *testing.T) (*SKUStore, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:product_sku_repository_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&productdomain.ProductSKU{}); err != nil {
		t.Fatalf("migrate product sku failed: %v", err)
	}
	return NewSKUStore(db), db
}

func TestSKUStoreListByProductSortOrderDescending(t *testing.T) {
	repo, _ := setupSKUStoreTest(t)

	high := &productdomain.ProductSKU{
		ProductID:      1,
		SKUCode:        "HIGH",
		PriceAmount:    money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:       true,
		SortOrder:      100,
		SpecValuesJSON: jsonmap.JSON{},
	}
	low := &productdomain.ProductSKU{
		ProductID:      1,
		SKUCode:        "LOW",
		PriceAmount:    money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:       true,
		SortOrder:      1,
		SpecValuesJSON: jsonmap.JSON{},
	}
	if err := repo.Create(high); err != nil {
		t.Fatalf("create high sort sku failed: %v", err)
	}
	if err := repo.Create(low); err != nil {
		t.Fatalf("create low sort sku failed: %v", err)
	}

	rows, err := repo.ListByProduct(1, true)
	if err != nil {
		t.Fatalf("list skus failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 skus, got %d", len(rows))
	}
	if rows[0].SKUCode != "HIGH" || rows[1].SKUCode != "LOW" {
		t.Fatalf("expected high sort_order first, got %s then %s", rows[0].SKUCode, rows[1].SKUCode)
	}
}

func TestProductSKUManualStockLifecycleMatchesProductSemantics(t *testing.T) {
	repo, db := setupSKUStoreTest(t)
	sku := &productdomain.ProductSKU{
		ProductID:        1,
		SKUCode:          "STOCK-LIFECYCLE",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(100)),
		ManualStockTotal: 10,
		IsActive:         true,
	}
	if err := repo.Create(sku); err != nil {
		t.Fatalf("create stock sku: %v", err)
	}

	assertAffected := func(operation string, affected int64, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s manual stock: %v", operation, err)
		}
		if affected != 1 {
			t.Fatalf("%s affected rows want 1 got %d", operation, affected)
		}
	}

	affected, err := repo.ReserveManualStock(sku.ID, 3)
	assertAffected("reserve", affected, err)
	affected, err = repo.ConsumeManualStock(sku.ID, 2)
	assertAffected("consume", affected, err)
	affected, err = repo.ReleaseManualStock(sku.ID, 1)
	assertAffected("release", affected, err)

	var reloaded productdomain.ProductSKU
	if err := db.First(&reloaded, sku.ID).Error; err != nil {
		t.Fatalf("reload stock sku: %v", err)
	}
	if reloaded.ManualStockTotal != 8 || reloaded.ManualStockLocked != 0 || reloaded.ManualStockSold != 2 {
		t.Fatalf("unexpected stock lifecycle result: %#v", reloaded)
	}

	unlimited := &productdomain.ProductSKU{
		ProductID:        1,
		SKUCode:          "STOCK-UNLIMITED",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(100)),
		ManualStockTotal: constants.ManualStockUnlimited,
		IsActive:         true,
	}
	if err := repo.Create(unlimited); err != nil {
		t.Fatalf("create unlimited sku: %v", err)
	}
	if affected, err := repo.ReserveManualStock(unlimited.ID, 1); err != nil || affected != 0 {
		t.Fatalf("unlimited reserve should be no-op, affected=%d err=%v", affected, err)
	}
	if affected, err := repo.ConsumeManualStock(unlimited.ID, 1); err != nil || affected != 0 {
		t.Fatalf("unlimited consume should be no-op, affected=%d err=%v", affected, err)
	}
}

func TestSKUStoreDeleteByProductHidesRowsAndRejectsStockMutations(t *testing.T) {
	repo, db := setupSKUStoreTest(t)
	sku := &productdomain.ProductSKU{
		ProductID:         7,
		SKUCode:           "SOFT-DELETED",
		PriceAmount:       money.FromDecimal(decimal.NewFromInt(100)),
		ManualStockTotal:  10,
		ManualStockLocked: 1,
		IsActive:          true,
	}
	if err := repo.Create(sku); err != nil {
		t.Fatalf("create sku: %v", err)
	}
	if err := repo.DeleteByProduct(sku.ProductID); err != nil {
		t.Fatalf("soft delete skus by product: %v", err)
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("id = ?", sku.ID).First(&persisted).Error; err != nil {
		t.Fatalf("load persisted soft-deleted sku: %v", err)
	}
	if persisted.DeletedAt == nil {
		t.Fatal("expected deleted_at to be persisted")
	}

	byID, err := repo.GetByID(sku.ID)
	if err != nil || byID != nil {
		t.Fatalf("soft-deleted sku must be hidden by id, sku=%#v err=%v", byID, err)
	}
	byCode, err := repo.GetByProductAndCode(sku.ProductID, sku.SKUCode)
	if err != nil || byCode != nil {
		t.Fatalf("soft-deleted sku must be hidden by code, sku=%#v err=%v", byCode, err)
	}
	rows, err := repo.ListByProduct(sku.ProductID, false)
	if err != nil || len(rows) != 0 {
		t.Fatalf("soft-deleted sku must be hidden from list, rows=%#v err=%v", rows, err)
	}

	for operation, mutate := range map[string]func() (int64, error){
		"reserve": func() (int64, error) { return repo.ReserveManualStock(sku.ID, 1) },
		"release": func() (int64, error) { return repo.ReleaseManualStock(sku.ID, 1) },
		"consume": func() (int64, error) { return repo.ConsumeManualStock(sku.ID, 1) },
	} {
		affected, err := mutate()
		if err != nil || affected != 0 {
			t.Fatalf("%s must not mutate soft-deleted sku, affected=%d err=%v", operation, affected, err)
		}
	}
}

// setupSKUStoreIsActiveTest 建立与生产一致的 SQLite 连接池约束（MaxOpenConns=1），
// 用于验证建档路径的显式 false 落库与事务内不死锁。
func setupSKUStoreIsActiveTest(t *testing.T) (*SKUStore, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:product_sku_is_active_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db failed: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&productdomain.ProductSKU{}); err != nil {
		t.Fatalf("migrate product sku failed: %v", err)
	}
	return NewSKUStore(db), db
}

func newTestSKU(productID uint, code string, isActive bool) productdomain.ProductSKU {
	return productdomain.ProductSKU{
		ProductID:      productID,
		SKUCode:        code,
		PriceAmount:    money.FromDecimal(decimal.NewFromInt(100)),
		SpecValuesJSON: jsonmap.JSON{},
		IsActive:       isActive,
	}
}

// TestSKUStoreCreatePersistsInactiveFlag 覆盖验收 (a)(b)：IsActive=false 建档必须落库 false，
// 且内存对象不能被 GORM 回填成 true。
func TestSKUStoreCreatePersistsInactiveFlag(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	sku := newTestSKU(1, "INACTIVE", false)
	if err := repo.Create(&sku); err != nil {
		t.Fatalf("create inactive sku failed: %v", err)
	}
	if sku.IsActive {
		t.Fatal("in-memory sku.IsActive must stay false after Create, got true")
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("id = ?", sku.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku failed: %v", err)
	}
	if persisted.IsActive {
		t.Fatal("persisted sku.is_active must be false, got true")
	}
}

// TestSKUStoreCreateKeepsActiveFlag 覆盖验收 (c)：默认语义不回退，true 落库 true，
// 且前台可买链路 ListByProduct(onlyActive=true) 仍能取到它。
func TestSKUStoreCreateKeepsActiveFlag(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	sku := newTestSKU(1, "ACTIVE", true)
	if err := repo.Create(&sku); err != nil {
		t.Fatalf("create active sku failed: %v", err)
	}
	if !sku.IsActive {
		t.Fatal("in-memory sku.IsActive must stay true after Create, got false")
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("id = ?", sku.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku failed: %v", err)
	}
	if !persisted.IsActive {
		t.Fatal("persisted sku.is_active must be true, got false")
	}

	rows, err := repo.ListByProduct(1, true)
	if err != nil {
		t.Fatalf("list active skus failed: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != sku.ID {
		t.Fatalf("active sku must remain visible to storefront, rows=%#v", rows)
	}
}

// TestSKUStoreInactiveSKUIsHiddenFromStorefront 覆盖验收 (d)：
// 下架 SKU 不能再出现在 onlyActive 列表里（前台详情/下单页据此隐藏并判定不可买）。
func TestSKUStoreInactiveSKUIsHiddenFromStorefront(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	inactive := newTestSKU(9, "HIDDEN", false)
	active := newTestSKU(9, "SELLABLE", true)
	if err := repo.Create(&inactive); err != nil {
		t.Fatalf("create inactive sku failed: %v", err)
	}
	if err := repo.Create(&active); err != nil {
		t.Fatalf("create active sku failed: %v", err)
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("id = ?", inactive.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku failed: %v", err)
	}
	if persisted.IsActive {
		t.Fatal("persisted sku.is_active must be false so the storefront hides it")
	}

	rows, err := repo.ListByProduct(9, true)
	if err != nil {
		t.Fatalf("list active skus failed: %v", err)
	}
	for _, row := range rows {
		if row.ID == inactive.ID {
			t.Fatal("inactive sku must not be listed as active (still buyable)")
		}
	}
	if len(rows) != 1 || rows[0].ID != active.ID {
		t.Fatalf("only the active sku may be listed, rows=%#v", rows)
	}
}

// TestSKUStoreCreateBatchPersistsMixedActiveFlags 覆盖验收 (e)：
// 批量建档混 true/false 时，false 的那些落库 false，true 的那些落库 true。
func TestSKUStoreCreateBatchPersistsMixedActiveFlags(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	items := []productdomain.ProductSKU{
		newTestSKU(3, "BATCH-ON-1", true),
		newTestSKU(3, "BATCH-OFF-1", false),
		newTestSKU(3, "BATCH-ON-2", true),
		newTestSKU(3, "BATCH-OFF-2", false),
	}
	if err := repo.CreateBatch(items); err != nil {
		t.Fatalf("create batch skus failed: %v", err)
	}

	wantActive := map[string]bool{
		"BATCH-ON-1":  true,
		"BATCH-OFF-1": false,
		"BATCH-ON-2":  true,
		"BATCH-OFF-2": false,
	}
	for i := range items {
		if items[i].IsActive != wantActive[items[i].SKUCode] {
			t.Fatalf("in-memory sku %s IsActive = %v, want %v", items[i].SKUCode, items[i].IsActive, wantActive[items[i].SKUCode])
		}
		var persisted productdomain.ProductSKU
		if err := db.Where("id = ?", items[i].ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload persisted sku %s failed: %v", items[i].SKUCode, err)
		}
		if persisted.IsActive != wantActive[items[i].SKUCode] {
			t.Fatalf("persisted sku %s is_active = %v, want %v", items[i].SKUCode, persisted.IsActive, wantActive[items[i].SKUCode])
		}
	}
}

// TestSKUStoreCreateInBoundTxPersistsInactiveFlag 覆盖验收 (f)：
// 事务绑定的 store（BindTx）同样必须落库 false。
func TestSKUStoreCreateInBoundTxPersistsInactiveFlag(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	sku := newTestSKU(5, "TX-INACTIVE", false)
	err := db.Transaction(func(tx *gorm.DB) error {
		return repo.BindTx(tx).Create(&sku)
	})
	if err != nil {
		t.Fatalf("create sku inside transaction failed: %v", err)
	}
	if sku.IsActive {
		t.Fatal("in-memory sku.IsActive must stay false inside transaction, got true")
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("id = ?", sku.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku failed: %v", err)
	}
	if persisted.IsActive {
		t.Fatal("persisted sku.is_active must be false inside transaction, got true")
	}
}

// TestSKUStoreCreateBatchInBoundTxPersistsInactiveFlag 覆盖验收 (e)+(f) 组合：
// 事务绑定的 store 上批量建档同样要保留 false。
func TestSKUStoreCreateBatchInBoundTxPersistsInactiveFlag(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	items := []productdomain.ProductSKU{
		newTestSKU(6, "TX-BATCH-ON", true),
		newTestSKU(6, "TX-BATCH-OFF", false),
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		return repo.BindTx(tx).CreateBatch(items)
	})
	if err != nil {
		t.Fatalf("create batch skus inside transaction failed: %v", err)
	}

	wantActive := map[string]bool{
		"TX-BATCH-ON":  true,
		"TX-BATCH-OFF": false,
	}
	for i := range items {
		var persisted productdomain.ProductSKU
		if err := db.Where("id = ?", items[i].ID).First(&persisted).Error; err != nil {
			t.Fatalf("reload persisted sku %s failed: %v", items[i].SKUCode, err)
		}
		if persisted.IsActive != wantActive[items[i].SKUCode] {
			t.Fatalf("persisted sku %s is_active = %v, want %v", items[i].SKUCode, persisted.IsActive, wantActive[items[i].SKUCode])
		}
	}
}

// TestSKUStoreKeepsColumnDefaultTrue 覆盖默认语义的显式断言：
// 本次只修「显式传 false 被吞」，默认语义不变——is_active 列的数据库 DEFAULT 仍是 true
// （未改 gorm tag / schema / migration），省略该列直接写入仍落库 true，
// 且读出路径 ListByProduct(onlyActive=true) 仍能取到它。
func TestSKUStoreKeepsColumnDefaultTrue(t *testing.T) {
	repo, db := setupSKUStoreIsActiveTest(t)

	now := time.Now()
	if err := db.Exec(
		"INSERT INTO product_skus (product_id, sku_code, spec_values_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		1, "COLUMN-DEFAULT", "{}", now, now,
	).Error; err != nil {
		t.Fatalf("raw insert without is_active failed: %v", err)
	}

	var persisted productdomain.ProductSKU
	if err := db.Where("sku_code = ?", "COLUMN-DEFAULT").First(&persisted).Error; err != nil {
		t.Fatalf("reload default-row sku failed: %v", err)
	}
	if !persisted.IsActive {
		t.Fatal("is_active column default must stay true, got false")
	}

	rows, err := repo.ListByProduct(1, true)
	if err != nil {
		t.Fatalf("list active skus failed: %v", err)
	}
	found := false
	for _, row := range rows {
		if row.ID == persisted.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("default-true sku must remain visible to the storefront, rows=%#v", rows)
	}
}
