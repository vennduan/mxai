package gormstore

import (
	"fmt"
	"testing"
	"time"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSKUMappingStoreListByProductMappingIDs(t *testing.T) {
	_, skuStore, _ := setupMappingStoreTest(t)

	for i, mappingID := range []uint{11, 11, 22} {
		if err := skuStore.Create(&mappingdomain.SKUMapping{
			ProductMappingID: mappingID,
			LocalSKUID:       uint(100 + i),
			UpstreamSKUID:    uint(200 + i),
		}); err != nil {
			t.Fatalf("create sku mapping failed: %v", err)
		}
	}

	if rows, err := skuStore.ListByProductMappingIDs(nil); err != nil || rows != nil {
		t.Fatalf("empty input should short-circuit: rows=%v err=%v", rows, err)
	}
	rows, err := skuStore.ListByProductMappingIDs([]uint{11})
	if err != nil || len(rows) != 2 {
		t.Fatalf("list by mapping ids: rows=%d err=%v, want 2", len(rows), err)
	}
}

func TestSKUMappingStoreGetByLocalSKUIDReturnsNilWhenMissing(t *testing.T) {
	_, skuStore, _ := setupMappingStoreTest(t)

	mapping, err := skuStore.GetByLocalSKUID(999)
	if err != nil || mapping != nil {
		t.Fatalf("missing sku mapping should be nil without error: mapping=%v err=%v", mapping, err)
	}
}

func TestSKUMappingStoreDeleteHidesRowsAndPersistsMarker(t *testing.T) {
	_, skuStore, db := setupMappingStoreTest(t)
	mapping := &mappingdomain.SKUMapping{
		ProductMappingID: 77,
		LocalSKUID:       88,
		UpstreamSKUID:    99,
	}
	if err := skuStore.Create(mapping); err != nil {
		t.Fatalf("create sku mapping: %v", err)
	}
	if err := skuStore.DeleteByProductMapping(mapping.ProductMappingID); err != nil {
		t.Fatalf("delete sku mapping: %v", err)
	}
	if got, err := skuStore.GetByLocalSKUID(mapping.LocalSKUID); err != nil || got != nil {
		t.Fatalf("GetByLocalSKUID after delete = %#v, %v; want nil, nil", got, err)
	}
	var persisted mappingdomain.SKUMapping
	if err := db.Where("id = ?", mapping.ID).First(&persisted).Error; err != nil {
		t.Fatalf("load persisted sku mapping: %v", err)
	}
	if persisted.DeletedAt == nil {
		t.Fatal("DeleteByProductMapping must persist deleted_at")
	}
}

// setupSKUMappingIsActiveTest 建立与生产一致的 SQLite 连接池约束（MaxOpenConns=1），
// 用于验证上游下架语义（UpstreamIsActive=false）的落库与事务内不死锁。
func setupSKUMappingIsActiveTest(t *testing.T) (*SKUMappingStore, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:sku_mapping_is_active_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db failed: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&siteconnectiondomain.Connection{},
		&mappingdomain.Mapping{},
		&mappingdomain.SKUMapping{},
	); err != nil {
		t.Fatalf("migrate mapping models failed: %v", err)
	}
	return NewSKUMappingStore(db), db
}

// TestSKUMappingStoreCreatePersistsInactiveFlag 覆盖验收 (a)(b)：
// 上游已下架（UpstreamIsActive=false）建档必须落库 false，内存对象也不能被回填成 true。
func TestSKUMappingStoreCreatePersistsInactiveFlag(t *testing.T) {
	repo, db := setupSKUMappingIsActiveTest(t)

	mapping := &mappingdomain.SKUMapping{
		ProductMappingID: 1,
		LocalSKUID:       10,
		UpstreamSKUID:    20,
		UpstreamIsActive: false,
	}
	if err := repo.Create(mapping); err != nil {
		t.Fatalf("create inactive sku mapping failed: %v", err)
	}
	if mapping.UpstreamIsActive {
		t.Fatal("in-memory mapping.UpstreamIsActive must stay false after Create, got true")
	}

	var persisted mappingdomain.SKUMapping
	if err := db.Where("id = ?", mapping.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku mapping failed: %v", err)
	}
	if persisted.UpstreamIsActive {
		t.Fatal("persisted sku_mappings.upstream_is_active must be false, got true")
	}
}

// TestSKUMappingStoreCreateKeepsActiveFlag 覆盖验收 (c)：默认语义不回退，true 落库 true。
func TestSKUMappingStoreCreateKeepsActiveFlag(t *testing.T) {
	repo, db := setupSKUMappingIsActiveTest(t)

	mapping := &mappingdomain.SKUMapping{
		ProductMappingID: 1,
		LocalSKUID:       11,
		UpstreamSKUID:    21,
		UpstreamIsActive: true,
	}
	if err := repo.Create(mapping); err != nil {
		t.Fatalf("create active sku mapping failed: %v", err)
	}
	if !mapping.UpstreamIsActive {
		t.Fatal("in-memory mapping.UpstreamIsActive must stay true after Create, got false")
	}

	var persisted mappingdomain.SKUMapping
	if err := db.Where("id = ?", mapping.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku mapping failed: %v", err)
	}
	if !persisted.UpstreamIsActive {
		t.Fatal("persisted sku_mappings.upstream_is_active must be true, got false")
	}

	got, err := repo.GetByLocalSKUID(mapping.LocalSKUID)
	if err != nil || got == nil {
		t.Fatalf("get sku mapping by local sku id failed: mapping=%v err=%v", got, err)
	}
	if !got.UpstreamIsActive {
		t.Fatal("active upstream mapping must remain orderable, got upstream_is_active=false")
	}
}

// TestSKUMappingStoreInactiveMappingBlocksOrdering 覆盖验收 (d)：
// 上游已下架的映射必须让前台「上游已下架、不可下单」这道闸生效
// （对照 internal/modules/catalog/product/transport/http/public_stock.go 的 !sm.UpstreamIsActive 判定）。
func TestSKUMappingStoreInactiveMappingBlocksOrdering(t *testing.T) {
	repo, db := setupSKUMappingIsActiveTest(t)

	inactive := &mappingdomain.SKUMapping{
		ProductMappingID: 1,
		LocalSKUID:       30,
		UpstreamSKUID:    40,
		UpstreamIsActive: false,
	}
	active := &mappingdomain.SKUMapping{
		ProductMappingID: 1,
		LocalSKUID:       31,
		UpstreamSKUID:    41,
		UpstreamIsActive: true,
	}
	if err := repo.Create(inactive); err != nil {
		t.Fatalf("create inactive sku mapping failed: %v", err)
	}
	if err := repo.Create(active); err != nil {
		t.Fatalf("create active sku mapping failed: %v", err)
	}

	sm, err := repo.GetByLocalSKUID(inactive.LocalSKUID)
	if err != nil || sm == nil {
		t.Fatalf("get inactive sku mapping failed: mapping=%v err=%v", sm, err)
	}
	// 前台下单闸门：映射缺失或上游已下架 ⇒ 不可下单。
	orderable := sm.UpstreamIsActive
	if orderable {
		t.Fatal("upstream delisted mapping must not be orderable, upstream_is_active was true")
	}

	var persisted mappingdomain.SKUMapping
	if err := db.Where("id = ?", inactive.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku mapping failed: %v", err)
	}
	if persisted.UpstreamIsActive {
		t.Fatal("persisted upstream_is_active must be false so the storefront blocks ordering")
	}
}

// TestSKUMappingStoreCreateInBoundTxPersistsInactiveFlag 覆盖验收 (f)：
// 事务绑定的 store（WithTx）同样必须落库 false。
func TestSKUMappingStoreCreateInBoundTxPersistsInactiveFlag(t *testing.T) {
	repo, db := setupSKUMappingIsActiveTest(t)

	mapping := &mappingdomain.SKUMapping{
		ProductMappingID: 1,
		LocalSKUID:       50,
		UpstreamSKUID:    60,
		UpstreamIsActive: false,
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		return repo.WithTx(tx).Create(mapping)
	})
	if err != nil {
		t.Fatalf("create sku mapping inside transaction failed: %v", err)
	}
	if mapping.UpstreamIsActive {
		t.Fatal("in-memory mapping.UpstreamIsActive must stay false inside transaction, got true")
	}

	var persisted mappingdomain.SKUMapping
	if err := db.Where("id = ?", mapping.ID).First(&persisted).Error; err != nil {
		t.Fatalf("reload persisted sku mapping failed: %v", err)
	}
	if persisted.UpstreamIsActive {
		t.Fatal("persisted sku_mappings.upstream_is_active must be false inside transaction, got true")
	}
}

// TestSKUMappingStoreKeepsColumnDefaultTrue 覆盖默认语义的显式断言：
// 本次只修「显式传 false 被吞」，默认语义不变——upstream_is_active 列的数据库 DEFAULT 仍是 true
// （未改 gorm tag / schema / migration），省略该列直接写入仍落库 true。
func TestSKUMappingStoreKeepsColumnDefaultTrue(t *testing.T) {
	_, db := setupSKUMappingIsActiveTest(t)

	now := time.Now()
	if err := db.Exec(
		"INSERT INTO sku_mappings (product_mapping_id, local_sku_id, upstream_sku_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
		1, 900, 901, now, now,
	).Error; err != nil {
		t.Fatalf("raw insert without upstream_is_active failed: %v", err)
	}

	var persisted mappingdomain.SKUMapping
	if err := db.Where("local_sku_id = ?", 900).First(&persisted).Error; err != nil {
		t.Fatalf("reload default-row sku mapping failed: %v", err)
	}
	if !persisted.UpstreamIsActive {
		t.Fatal("upstream_is_active column default must stay true, got false")
	}
}
