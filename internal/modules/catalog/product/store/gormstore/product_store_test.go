package gormstore

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"

	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func setupProductStoreTest(t *testing.T) (*ProductStore, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:product_repository_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&cardsecretdomain.Secret{},
		&siteconnectiondomain.Connection{},
		&mappingdomain.Mapping{},
		&mappingdomain.SKUMapping{},
	); err != nil {
		t.Fatalf("migrate product/sku/card_secret/mappings failed: %v", err)
	}
	defaultCategory := categorydomain.Category{
		ID:       1,
		Slug:     "default-test-category",
		NameJSON: jsonmap.JSON{"zh-CN": "default"},
		IsActive: true,
	}
	if err := db.Create(&defaultCategory).Error; err != nil {
		t.Fatalf("seed default category failed: %v", err)
	}
	return NewProductStore(db), db
}

func createManualProduct(t *testing.T, repo *ProductStore, slug string, total int, locked int, sold int) *productdomain.Product {
	t.Helper()
	product := &productdomain.Product{
		CategoryID:        1,
		Slug:              slug,
		TitleJSON:         jsonmap.JSON{"zh-CN": "测试商品"},
		PriceAmount:       money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:      constants.ProductPurchaseMember,
		FulfillmentType:   constants.FulfillmentTypeManual,
		ManualStockTotal:  total,
		ManualStockLocked: locked,
		ManualStockSold:   sold,
		IsActive:          true,
	}
	if err := repo.Create(product); err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	return product
}

func createManualSKU(t *testing.T, db *gorm.DB, productID uint, code string, total int, locked int, sold int, isActive bool) *productdomain.ProductSKU {
	t.Helper()
	sku := &productdomain.ProductSKU{
		ProductID:         productID,
		SKUCode:           code,
		PriceAmount:       money.FromDecimal(decimal.NewFromInt(100)),
		ManualStockTotal:  total,
		ManualStockLocked: locked,
		ManualStockSold:   sold,
		IsActive:          true,
		SortOrder:         0,
	}
	if err := db.Create(sku).Error; err != nil {
		t.Fatalf("create sku failed: %v", err)
	}
	if !isActive {
		sku.IsActive = false
		if err := db.Save(sku).Error; err != nil {
			t.Fatalf("update inactive sku failed: %v", err)
		}
	}
	return sku
}

func createAutoProduct(t *testing.T, repo *ProductStore, slug string) *productdomain.Product {
	t.Helper()
	product := &productdomain.Product{
		CategoryID:      1,
		Slug:            slug,
		TitleJSON:       jsonmap.JSON{"zh-CN": "自动发货商品"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
	}
	if err := repo.Create(product); err != nil {
		t.Fatalf("create auto product failed: %v", err)
	}
	return product
}

func createAvailableCardSecrets(t *testing.T, db *gorm.DB, productID uint, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		secret := &cardsecretdomain.Secret{
			ProductID: productID,
			SKUID:     0,
			Secret:    fmt.Sprintf("AUTO-SECRET-%d-%d", productID, i),
			Status:    cardsecretdomain.StatusAvailable,
		}
		if err := db.Create(secret).Error; err != nil {
			t.Fatalf("create card secret failed: %v", err)
		}
	}
}

func TestManualStockReserveReleaseConsumeLifecycle(t *testing.T) {
	repo, db := setupProductStoreTest(t)
	product := createManualProduct(t, repo, "manual-stock-lifecycle", 10, 0, 0)

	affected, err := repo.ReserveManualStock(product.ID, 3)
	if err != nil {
		t.Fatalf("reserve stock failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("reserve affected want 1 got %d", affected)
	}

	affected, err = repo.ConsumeManualStock(product.ID, 2)
	if err != nil {
		t.Fatalf("consume stock failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("consume affected want 1 got %d", affected)
	}

	affected, err = repo.ReleaseManualStock(product.ID, 1)
	if err != nil {
		t.Fatalf("release stock failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("release affected want 1 got %d", affected)
	}

	var got productdomain.Product
	if err := db.First(&got, product.ID).Error; err != nil {
		t.Fatalf("reload product failed: %v", err)
	}
	if got.ManualStockTotal != 8 {
		t.Fatalf("total want 8 got %d", got.ManualStockTotal)
	}
	if got.ManualStockLocked != 0 {
		t.Fatalf("locked want 0 got %d", got.ManualStockLocked)
	}
	if got.ManualStockSold != 2 {
		t.Fatalf("sold want 2 got %d", got.ManualStockSold)
	}

	affected, err = repo.ReserveManualStock(product.ID, 9)
	if err != nil {
		t.Fatalf("reserve over available failed: %v", err)
	}
	if affected != 0 {
		t.Fatalf("reserve over available affected want 0 got %d", affected)
	}

	affected, err = repo.ReserveManualStock(product.ID, 8)
	if err != nil {
		t.Fatalf("reserve exact available failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("reserve exact available affected want 1 got %d", affected)
	}
}

func TestManualStockConsumeWithLegacyUnreservedOrder(t *testing.T) {
	repo, db := setupProductStoreTest(t)
	product := createManualProduct(t, repo, "manual-stock-legacy", 5, 0, 1)

	affected, err := repo.ConsumeManualStock(product.ID, 2)
	if err != nil {
		t.Fatalf("consume stock failed: %v", err)
	}
	if affected != 1 {
		t.Fatalf("consume affected want 1 got %d", affected)
	}

	var got productdomain.Product
	if err := db.First(&got, product.ID).Error; err != nil {
		t.Fatalf("reload product failed: %v", err)
	}
	if got.ManualStockTotal != 3 {
		t.Fatalf("total want 3 got %d", got.ManualStockTotal)
	}
	if got.ManualStockLocked != 0 {
		t.Fatalf("locked want 0 got %d", got.ManualStockLocked)
	}
	if got.ManualStockSold != 3 {
		t.Fatalf("sold want 3 got %d", got.ManualStockSold)
	}
}

func TestManualStockUnlimitedDoesNotReserve(t *testing.T) {
	repo, _ := setupProductStoreTest(t)
	product := createManualProduct(t, repo, "manual-stock-unlimited", constants.ManualStockUnlimited, 0, 0)

	affected, err := repo.ReserveManualStock(product.ID, 1)
	if err != nil {
		t.Fatalf("reserve unlimited stock failed: %v", err)
	}
	if affected != 0 {
		t.Fatalf("reserve unlimited affected want 0 got %d", affected)
	}

	affected, err = repo.ConsumeManualStock(product.ID, 1)
	if err != nil {
		t.Fatalf("consume unlimited stock failed: %v", err)
	}
	if affected != 0 {
		t.Fatalf("consume unlimited affected want 0 got %d", affected)
	}
}

func TestProductStoreSoftDeleteHidesProductAndRejectsStockMutations(t *testing.T) {
	repo, db := setupProductStoreTest(t)
	product := createManualProduct(t, repo, "soft-deleted-product", 10, 1, 0)

	if err := repo.Delete(strconv.FormatUint(uint64(product.ID), 10)); err != nil {
		t.Fatalf("soft delete product failed: %v", err)
	}

	var persisted productdomain.Product
	if err := db.Where("id = ?", product.ID).First(&persisted).Error; err != nil {
		t.Fatalf("load persisted soft-deleted product failed: %v", err)
	}
	if persisted.DeletedAt == nil {
		t.Fatal("expected deleted_at to be persisted")
	}

	byID, err := repo.GetByID(strconv.FormatUint(uint64(product.ID), 10))
	if err != nil || byID != nil {
		t.Fatalf("soft-deleted product must be hidden by id, product=%#v err=%v", byID, err)
	}
	adminByID, err := repo.GetAdminByID(strconv.FormatUint(uint64(product.ID), 10))
	if err != nil || adminByID != nil {
		t.Fatalf("soft-deleted product must be hidden from admin lookup, product=%#v err=%v", adminByID, err)
	}
	bySlug, err := repo.GetBySlug(product.Slug, false)
	if err != nil || bySlug != nil {
		t.Fatalf("soft-deleted product must be hidden by slug, product=%#v err=%v", bySlug, err)
	}
	rows, total, err := repo.List(productcontract.ListFilter{})
	if err != nil {
		t.Fatalf("list products failed: %v", err)
	}
	if total != 0 || len(rows) != 0 {
		t.Fatalf("soft-deleted product must be absent from list, total=%d rows=%#v", total, rows)
	}
	// 唯一索引仍约束已删除商品，slug 查重必须把它算进去
	count, err := repo.CountBySlug(product.Slug, nil)
	if err != nil || count != 1 {
		t.Fatalf("soft-deleted product must still occupy its slug, count=%d err=%v", count, err)
	}

	for operation, mutate := range map[string]func() (int64, error){
		"reserve": func() (int64, error) { return repo.ReserveManualStock(product.ID, 1) },
		"release": func() (int64, error) { return repo.ReleaseManualStock(product.ID, 1) },
		"consume": func() (int64, error) { return repo.ConsumeManualStock(product.ID, 1) },
	} {
		affected, err := mutate()
		if err != nil || affected != 0 {
			t.Fatalf("%s must not mutate soft-deleted product, affected=%d err=%v", operation, affected, err)
		}
	}
}

func TestProductStorePreloadsOnlyVisibleSKUs(t *testing.T) {
	repo, db := setupProductStoreTest(t)
	product := createManualProduct(t, repo, "visible-skus-only", 10, 0, 0)
	visible := createManualSKU(t, db, product.ID, "VISIBLE", 1, 0, 0, true)
	deleted := createManualSKU(t, db, product.ID, "DELETED", 1, 0, 0, true)
	deletedAt := time.Now()
	if err := db.Model(&productdomain.ProductSKU{}).Where("id = ?", deleted.ID).Update("deleted_at", deletedAt).Error; err != nil {
		t.Fatalf("soft delete sku fixture failed: %v", err)
	}

	got, err := repo.GetAdminByID(strconv.FormatUint(uint64(product.ID), 10))
	if err != nil {
		t.Fatalf("get product with skus failed: %v", err)
	}
	if got == nil || len(got.SKUs) != 1 || got.SKUs[0].ID != visible.ID {
		t.Fatalf("expected only visible sku %d, got %#v", visible.ID, got)
	}
}

func TestListManualStockStatusUsesActiveSKURemaining(t *testing.T) {
	repo, db := setupProductStoreTest(t)

	lowBySKU := createManualProduct(t, repo, "low-by-sku", 1, 0, 0)
	createManualSKU(t, db, lowBySKU.ID, "LOW", 0, 0, 1, true)

	normalBySKU := createManualProduct(t, repo, "normal-by-sku", 0, 0, 0)
	createManualSKU(t, db, normalBySKU.ID, "NORMAL", 2, 0, 0, true)

	unlimitedBySKU := createManualProduct(t, repo, "unlimited-by-sku", 0, 0, 0)
	createManualSKU(t, db, unlimitedBySKU.ID, "UNLIMITED", constants.ManualStockUnlimited, 0, 0, true)

	lowByFallback := createManualProduct(t, repo, "low-by-fallback", 0, 0, 0)
	createManualSKU(t, db, lowByFallback.ID, "INACTIVE-LOW", 5, 0, 0, false)

	normalByFallback := createManualProduct(t, repo, "normal-by-fallback", 3, 0, 0)
	createManualSKU(t, db, normalByFallback.ID, "INACTIVE-NORMAL", 0, 0, 0, false)

	unlimitedByFallback := createManualProduct(t, repo, "unlimited-by-fallback", constants.ManualStockUnlimited, 0, 0)
	createManualSKU(t, db, unlimitedByFallback.ID, "INACTIVE-UNLIMITED", 0, 0, 0, false)

	checkSlugs := func(status string, expected map[string]bool) {
		products, _, err := repo.List(productcontract.ListFilter{
			Page:              1,
			PageSize:          100,
			StockStatus:       status,
			LowStockThreshold: 5,
		})
		if err != nil {
			t.Fatalf("list products by status=%s failed: %v", status, err)
		}
		got := make(map[string]bool, len(products))
		for _, item := range products {
			got[item.Slug] = true
		}
		for slug, want := range expected {
			if got[slug] != want {
				t.Fatalf("status=%s expect slug=%s present=%v got=%v", status, slug, want, got[slug])
			}
		}
	}

	checkSlugs("low", map[string]bool{
		lowBySKU.Slug:            true,
		lowByFallback.Slug:       true,
		normalBySKU.Slug:         false,
		normalByFallback.Slug:    false,
		unlimitedBySKU.Slug:      false,
		unlimitedByFallback.Slug: false,
	})

	checkSlugs("normal", map[string]bool{
		normalBySKU.Slug:         true,
		normalByFallback.Slug:    true,
		lowBySKU.Slug:            false,
		lowByFallback.Slug:       false,
		unlimitedBySKU.Slug:      false,
		unlimitedByFallback.Slug: false,
	})

	checkSlugs("unlimited", map[string]bool{
		unlimitedBySKU.Slug:      true,
		unlimitedByFallback.Slug: true,
		normalBySKU.Slug:         false,
		normalByFallback.Slug:    false,
		lowBySKU.Slug:            false,
		lowByFallback.Slug:       false,
	})
}

func TestListStockStatusAutoUsesLowStockThreshold(t *testing.T) {
	repo, db := setupProductStoreTest(t)

	createAutoProduct(t, repo, "auto-low-0")
	low3 := createAutoProduct(t, repo, "auto-low-3")
	normal6 := createAutoProduct(t, repo, "auto-normal-6")

	createAvailableCardSecrets(t, db, low3.ID, 3)
	createAvailableCardSecrets(t, db, normal6.ID, 6)

	checkSlugs := func(status string, expected map[string]bool) {
		products, _, err := repo.List(productcontract.ListFilter{
			Page:              1,
			PageSize:          100,
			StockStatus:       status,
			LowStockThreshold: 5,
		})
		if err != nil {
			t.Fatalf("list products by status=%s failed: %v", status, err)
		}

		got := make(map[string]bool, len(products))
		for _, item := range products {
			got[item.Slug] = true
		}

		for slug, want := range expected {
			if got[slug] != want {
				t.Fatalf("status=%s expect slug=%s present=%v got=%v", status, slug, want, got[slug])
			}
		}
	}

	checkSlugs("low", map[string]bool{
		"auto-low-0":    true,
		"auto-low-3":    true,
		"auto-normal-6": false,
	})

	checkSlugs("normal", map[string]bool{
		"auto-low-0":    false,
		"auto-low-3":    false,
		"auto-normal-6": true,
	})
}

func TestProductRepositoryListSortOrderDescending(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	high := &productdomain.Product{
		CategoryID:  1,
		Slug:        "high-sort-product",
		TitleJSON:   jsonmap.JSON{"zh-CN": "high"},
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
		SortOrder:   100,
	}
	low := &productdomain.Product{
		CategoryID:  1,
		Slug:        "low-sort-product",
		TitleJSON:   jsonmap.JSON{"zh-CN": "low"},
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
		SortOrder:   1,
	}
	if err := repo.Create(high); err != nil {
		t.Fatalf("create high sort product failed: %v", err)
	}
	if err := repo.Create(low); err != nil {
		t.Fatalf("create low sort product failed: %v", err)
	}

	rows, total, err := repo.List(productcontract.ListFilter{
		Page:       1,
		PageSize:   20,
		OnlyActive: true,
	})
	if err != nil {
		t.Fatalf("list products failed: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total=2, got %d", total)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 products, got %d", len(rows))
	}
	if rows[0].Slug != "high-sort-product" || rows[1].Slug != "low-sort-product" {
		t.Fatalf("expected high sort_order first, got %s then %s", rows[0].Slug, rows[1].Slug)
	}
}

func TestProductRepositoryListSupportsNumericIDSearch(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	target := &productdomain.Product{
		CategoryID:      1,
		Slug:            "numeric-id-search-target",
		TitleJSON:       jsonmap.JSON{"zh-CN": "数字搜索目标"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
	}
	if err := repo.Create(target); err != nil {
		t.Fatalf("create target product failed: %v", err)
	}

	other := &productdomain.Product{
		CategoryID:      1,
		Slug:            "numeric-id-search-other",
		TitleJSON:       jsonmap.JSON{"zh-CN": "另一个商品"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
	}
	if err := repo.Create(other); err != nil {
		t.Fatalf("create other product failed: %v", err)
	}

	rows, total, err := repo.List(productcontract.ListFilter{
		Page:       1,
		PageSize:   20,
		Search:     strconv.FormatUint(uint64(target.ID), 10),
		OnlyActive: true,
	})
	if err != nil {
		t.Fatalf("search by numeric product id failed: %v", err)
	}
	if total == 0 || len(rows) == 0 {
		t.Fatalf("search by numeric product id should return target product")
	}
	if rows[0].ID != target.ID {
		found := false
		for _, row := range rows {
			if row.ID == target.ID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("search result missing target product id=%d rows=%+v", target.ID, rows)
		}
	}
}

func TestProductRepositoryListFiltersWholesalePrices(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	withWholesale := &productdomain.Product{
		CategoryID:      1,
		Slug:            "with-wholesale",
		TitleJSON:       jsonmap.JSON{"zh-CN": "有批发价"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		WholesalePrices: productdomain.WholesalePriceTiers{{MinQuantity: 5, UnitPrice: money.FromDecimal(decimal.NewFromInt(80))}},
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
	}
	if err := repo.Create(withWholesale); err != nil {
		t.Fatalf("create product with wholesale failed: %v", err)
	}

	withoutWholesale := &productdomain.Product{
		CategoryID:      1,
		Slug:            "without-wholesale",
		TitleJSON:       jsonmap.JSON{"zh-CN": "无批发价"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
	}
	if err := repo.Create(withoutWholesale); err != nil {
		t.Fatalf("create product without wholesale failed: %v", err)
	}

	enabled := true
	rows, _, err := repo.List(productcontract.ListFilter{Page: 1, PageSize: 20, HasWholesalePrices: &enabled})
	if err != nil {
		t.Fatalf("list products with wholesale failed: %v", err)
	}
	if len(rows) != 1 || rows[0].Slug != withWholesale.Slug {
		t.Fatalf("expected only product with wholesale, got %+v", rows)
	}

	disabled := false
	rows, _, err = repo.List(productcontract.ListFilter{Page: 1, PageSize: 20, HasWholesalePrices: &disabled})
	if err != nil {
		t.Fatalf("list products without wholesale failed: %v", err)
	}
	got := make(map[string]bool, len(rows))
	for _, row := range rows {
		got[row.Slug] = true
	}
	if got[withWholesale.Slug] {
		t.Fatalf("product with wholesale should not be returned: %+v", rows)
	}
	if !got[withoutWholesale.Slug] {
		t.Fatalf("product without wholesale missing: %+v", rows)
	}
}

func createActiveStateProduct(t *testing.T, repo *ProductStore, slug string, title string, isActive bool, wholesale bool) *productdomain.Product {
	t.Helper()
	product := &productdomain.Product{
		CategoryID:       1,
		Slug:             slug,
		TitleJSON:        jsonmap.JSON{"zh-CN": title},
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:     constants.ProductPurchaseMember,
		FulfillmentType:  constants.FulfillmentTypeManual,
		ManualStockTotal: 10,
		IsActive:         isActive,
	}
	if wholesale {
		product.WholesalePrices = productdomain.WholesalePriceTiers{{MinQuantity: 5, UnitPrice: money.FromDecimal(decimal.NewFromInt(80))}}
	}
	if err := repo.Create(product); err != nil {
		t.Fatalf("create product %s failed: %v", slug, err)
	}
	return product
}

func listSlugs(t *testing.T, repo *ProductStore, filter productcontract.ListFilter) map[string]bool {
	t.Helper()
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = 50
	}
	rows, _, err := repo.List(filter)
	if err != nil {
		t.Fatalf("list products failed: %v", err)
	}
	got := make(map[string]bool, len(rows))
	for _, row := range rows {
		got[row.Slug] = true
	}
	return got
}

// 上架状态筛选是三态的：nil 不限、true 仅已上架、false 仅已下架。
func TestProductRepositoryListFiltersActiveState(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	active := createActiveStateProduct(t, repo, "state-active", "上架商品", true, false)
	inactive := createActiveStateProduct(t, repo, "state-inactive", "下架商品", false, false)

	onlyActive := true
	got := listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyActive})
	if !got[active.Slug] || got[inactive.Slug] {
		t.Fatalf("IsActive=true should return only the active product, got %+v", got)
	}

	onlyInactive := false
	got = listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyInactive})
	if !got[inactive.Slug] || got[active.Slug] {
		t.Fatalf("IsActive=false should return only the inactive product, got %+v", got)
	}

	got = listSlugs(t, repo, productcontract.ListFilter{})
	if !got[active.Slug] || !got[inactive.Slug] {
		t.Fatalf("IsActive=nil should return both products, got %+v", got)
	}
}

// 上架状态必须与搜索、批发价、库存状态等条件按 AND 组合，不能互相覆盖。
func TestProductRepositoryListCombinesActiveStateWithOtherFilters(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	activeHit := createActiveStateProduct(t, repo, "combo-active-hit", "组合命中商品", true, true)
	inactiveHit := createActiveStateProduct(t, repo, "combo-inactive-hit", "组合命中商品", false, true)
	inactiveNoWholesale := createActiveStateProduct(t, repo, "combo-inactive-nowholesale", "组合命中商品", false, false)
	unrelated := createActiveStateProduct(t, repo, "other-active", "无关商品", true, true)

	onlyInactive := false
	withWholesale := true

	// 下架 + 有批发价：只剩 inactiveHit
	got := listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyInactive, HasWholesalePrices: &withWholesale})
	if !got[inactiveHit.Slug] || got[inactiveNoWholesale.Slug] || got[activeHit.Slug] || got[unrelated.Slug] {
		t.Fatalf("inactive+wholesale combination mismatch: %+v", got)
	}

	// 下架 + 搜索：命中两个下架商品，且排除已上架的 activeHit
	got = listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyInactive, Search: "组合命中"})
	if !got[inactiveHit.Slug] || !got[inactiveNoWholesale.Slug] || got[activeHit.Slug] || got[unrelated.Slug] {
		t.Fatalf("inactive+search combination mismatch: %+v", got)
	}

	// 已上架 + 搜索：只剩 activeHit
	onlyActive := true
	got = listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyActive, Search: "组合命中"})
	if !got[activeHit.Slug] || len(got) != 1 {
		t.Fatalf("active+search combination mismatch: %+v", got)
	}

	// 下架 + 库存正常：manual 商品剩余 10 > 0，两个下架商品都命中；再叠加批发价收窄到 1 个
	got = listSlugs(t, repo, productcontract.ListFilter{
		IsActive:           &onlyInactive,
		StockStatus:        "normal",
		LowStockThreshold:  5,
		HasWholesalePrices: &withWholesale,
	})
	if !got[inactiveHit.Slug] || len(got) != 1 {
		t.Fatalf("inactive+stock+wholesale combination mismatch: %+v", got)
	}

	// 搜索无命中时，即使上架状态匹配也必须返回空集
	got = listSlugs(t, repo, productcontract.ListFilter{IsActive: &onlyInactive, Search: "不存在的关键词"})
	if len(got) != 0 {
		t.Fatalf("non-matching search should return nothing, got %+v", got)
	}
}

// OnlyActive 是公开侧强制的「必须上架」，不应被 IsActive=false 反向覆盖成空集。
func TestProductRepositoryListOnlyActiveTakesPrecedenceOverIsActive(t *testing.T) {
	repo, _ := setupProductStoreTest(t)

	active := createActiveStateProduct(t, repo, "precedence-active", "上架商品", true, false)
	createActiveStateProduct(t, repo, "precedence-inactive", "下架商品", false, false)

	onlyInactive := false
	got := listSlugs(t, repo, productcontract.ListFilter{OnlyActive: true, IsActive: &onlyInactive})
	if !got[active.Slug] || len(got) != 1 {
		t.Fatalf("OnlyActive should win over IsActive, got %+v", got)
	}
}

// 增量同步的 updated_after 必须能看到 SKU 库存与卡密变化，它们不会改动商品行本身。
func TestProductRepositoryListUpdatedAfterIncludesStockChanges(t *testing.T) {
	repo, db := setupProductStoreTest(t)
	// 钉 UTC 形态时刻：本用例的库没配 NowFunc（setupProductStoreTest 用默认
	// 落库），游标侧修复后 product_store.go:99 会把 after 归一到 UTC 形态，
	// 若这里仍按机器本地钟面钉行，+08 机器上就会与 UTC 游标混形、把"未变更"
	// 行误判为增量命中。生产行本就是 UTC 形态（db.go:44 NowFunc=UTC），按
	// UTC 钉才与实际一致，且与机器时区无关。
	old := time.Now().UTC().Add(-2 * time.Hour)
	mk := func(slug string) *productdomain.Product {
		p := createManualProduct(t, repo, slug, 10, 0, 0)
		sku := productdomain.ProductSKU{ProductID: p.ID, SKUCode: "DEFAULT", PriceAmount: money.FromDecimal(decimal.NewFromInt(1)), ManualStockTotal: 10, IsActive: true}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatalf("create sku failed: %v", err)
		}
		db.Model(&productdomain.Product{}).Where("id = ?", p.ID).UpdateColumn("updated_at", old)
		db.Model(&productdomain.ProductSKU{}).Where("product_id = ?", p.ID).UpdateColumn("updated_at", old)
		return p
	}
	skuChanged := mk("updated-after-sku")
	cardChanged := mk("updated-after-card")
	untouched := mk("updated-after-untouched")

	var sku productdomain.ProductSKU
	db.Where("product_id = ?", skuChanged.ID).First(&sku)
	if _, err := NewSKUStore(db).ReserveManualStock(sku.ID, 1); err != nil {
		t.Fatalf("reserve sku stock failed: %v", err)
	}
	secret := cardsecretdomain.Secret{ProductID: cardChanged.ID, SKUID: 1, Secret: "S", Status: cardsecretdomain.StatusAvailable}
	if err := db.Create(&secret).Error; err != nil {
		t.Fatalf("create card secret failed: %v", err)
	}

	after := time.Now().Add(-time.Hour)
	rows, _, err := repo.List(productcontract.ListFilter{Page: 1, PageSize: 20, UpdatedAfter: &after})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	got := map[uint]bool{}
	for _, row := range rows {
		got[row.ID] = true
	}
	if !got[skuChanged.ID] || !got[cardChanged.ID] || got[untouched.ID] {
		t.Fatalf("unexpected incremental rows: sku=%v card=%v untouched=%v", got[skuChanged.ID], got[cardChanged.ID], got[untouched.ID])
	}
}

func createSortFilterProduct(t *testing.T, repo *ProductStore, slug string, price int64, sortOrder int, tags ...string) *productdomain.Product {
	t.Helper()
	product := &productdomain.Product{
		CategoryID:       1,
		Slug:             slug,
		TitleJSON:        jsonmap.JSON{"zh-CN": slug},
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(price)),
		PurchaseType:     constants.ProductPurchaseMember,
		FulfillmentType:  constants.FulfillmentTypeManual,
		ManualStockTotal: 10,
		IsActive:         true,
		SortOrder:        sortOrder,
		Tags:             jsonslice.Strings(tags),
	}
	if err := repo.Create(product); err != nil {
		t.Fatalf("create product %s failed: %v", slug, err)
	}
	return product
}

func listSlugsInOrder(t *testing.T, repo *ProductStore, filter productcontract.ListFilter) []string {
	t.Helper()
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = 50
	}
	rows, _, err := repo.List(filter)
	if err != nil {
		t.Fatalf("list products failed: %v", err)
	}
	slugs := make([]string, 0, len(rows))
	for _, row := range rows {
		slugs = append(slugs, row.Slug)
	}
	return slugs
}

func TestProductRepositoryListSortWhitelist(t *testing.T) {
	repo, _ := setupProductStoreTest(t)
	// sort_order 与价格刻意反向，确保排序键真的生效。
	createSortFilterProduct(t, repo, "sort-mid", 200, 20)
	createSortFilterProduct(t, repo, "sort-cheap", 50, 10)
	createSortFilterProduct(t, repo, "sort-expensive", 900, 30)

	tests := []struct {
		name string
		sort string
		want []string
	}{
		{"price ascending", "price_asc", []string{"sort-cheap", "sort-mid", "sort-expensive"}},
		{"price descending", "price_desc", []string{"sort-expensive", "sort-mid", "sort-cheap"}},
		{"default sort order", "", []string{"sort-expensive", "sort-mid", "sort-cheap"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := listSlugsInOrder(t, repo, productcontract.ListFilter{Sort: tc.sort, OnlyActive: true})
			if len(got) != len(tc.want) {
				t.Fatalf("sort=%q want %v got %v", tc.sort, tc.want, got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("sort=%q want %v got %v", tc.sort, tc.want, got)
				}
			}
		})
	}
}

func TestProductRepositoryListInvalidSortFallsBackToDefaultWithoutError(t *testing.T) {
	repo, _ := setupProductStoreTest(t)
	createSortFilterProduct(t, repo, "fallback-low", 10, 1)
	createSortFilterProduct(t, repo, "fallback-high", 10, 100)

	defaultOrder := listSlugsInOrder(t, repo, productcontract.ListFilter{OnlyActive: true})
	if len(defaultOrder) != 2 || defaultOrder[0] != "fallback-high" {
		t.Fatalf("unexpected default order: %v", defaultOrder)
	}

	for _, sort := range []string{
		"price;DROP TABLE products",
		"price_amount DESC; --",
		"id",
		"random nonsense",
	} {
		got := listSlugsInOrder(t, repo, productcontract.ListFilter{Sort: sort, OnlyActive: true})
		if len(got) != 2 || got[0] != "fallback-high" || got[1] != "fallback-low" {
			t.Fatalf("sort=%q must fall back to default order, got %v", sort, got)
		}
	}

	var count int64
	if err := repo.db.Model(&productdomain.Product{}).Count(&count).Error; err != nil {
		t.Fatalf("count products after injection attempts: %v", err)
	}
	if count != 2 {
		t.Fatalf("injection attempts must not mutate table, count=%d", count)
	}
}

func TestProductRepositoryListFiltersPriceRange(t *testing.T) {
	repo, _ := setupProductStoreTest(t)
	createSortFilterProduct(t, repo, "price-10", 10, 0)
	createSortFilterProduct(t, repo, "price-50", 50, 0)
	createSortFilterProduct(t, repo, "price-100", 100, 0)
	createSortFilterProduct(t, repo, "price-500", 500, 0)

	min := decimal.NewFromInt(50)
	max := decimal.NewFromInt(100)

	got := listSlugs(t, repo, productcontract.ListFilter{PriceMin: &min, PriceMax: &max, OnlyActive: true})
	if !got["price-50"] || !got["price-100"] {
		t.Fatalf("price range [50,100] must include bounds, got %v", got)
	}
	if got["price-10"] || got["price-500"] {
		t.Fatalf("price range [50,100] must exclude out-of-range rows, got %v", got)
	}

	onlyMin := listSlugs(t, repo, productcontract.ListFilter{PriceMin: &min, OnlyActive: true})
	if onlyMin["price-10"] || !onlyMin["price-50"] || !onlyMin["price-100"] || !onlyMin["price-500"] {
		t.Fatalf("price_min=50 filter mismatch: %v", onlyMin)
	}

	onlyMax := listSlugs(t, repo, productcontract.ListFilter{PriceMax: &max, OnlyActive: true})
	if !onlyMax["price-10"] || !onlyMax["price-50"] || !onlyMax["price-100"] || onlyMax["price-500"] {
		t.Fatalf("price_max=100 filter mismatch: %v", onlyMax)
	}
}

func TestProductRepositoryListFiltersTag(t *testing.T) {
	repo, _ := setupProductStoreTest(t)
	createSortFilterProduct(t, repo, "tag-hot", 10, 0, "hot", "new")
	createSortFilterProduct(t, repo, "tag-new", 10, 0, "new")
	createSortFilterProduct(t, repo, "tag-none", 10, 0)

	got := listSlugs(t, repo, productcontract.ListFilter{Tag: "hot", OnlyActive: true})
	if !got["tag-hot"] || got["tag-new"] || got["tag-none"] {
		t.Fatalf("tag=hot filter mismatch: %v", got)
	}

	got = listSlugs(t, repo, productcontract.ListFilter{Tag: "new", OnlyActive: true})
	if !got["tag-hot"] || !got["tag-new"] || got["tag-none"] {
		t.Fatalf("tag=new filter mismatch: %v", got)
	}

	// 注入尝试：作为普通字符串匹配，既不能报错也不能匹配到任何行。
	for _, tag := range []string{"' OR 1=1 --", "hot' OR '1'='1", "'; DROP TABLE products; --"} {
		got = listSlugs(t, repo, productcontract.ListFilter{Tag: tag, OnlyActive: true})
		if len(got) != 0 {
			t.Fatalf("tag=%q must match nothing, got %v", tag, got)
		}
	}
}

// ---------------------------------------------------------------------------
// 上游 v1.6.2 27a7f4ec 对应场景的回归锚：增量同步游标时区（item 686）。
//
// 机制（已由玉环生产只读实测 + 参数侧探针独立坐实，本文件不重复证明驱动
// 行为，只钉住本仓库 store 层的端到端行为）：
//
//  1. 本站写侧（internal/platform/database/gormdb/db.go:44 的
//     NowFunc: time.Now().UTC()）把 GORM autoUpdateTime 按 UTC 写库；
//     glebarez/go-sqlite 把 time.Time 按其自身 location 序列化为带偏移
//     文本（driver 默认 writeTimeFormat = parseTimeFormats[0] =
//     "2006-01-02 15:04:05.999999999-07:00"，即生产备份形态
//     "2026-12-10 04:44:49.933358377+00:00"）。绑定 time.Time 查询参数
//     同样按其 location 序列化（保留偏移）。
//     注意：把该列直接 SELECT 进 Go string 会看到 "T"/"Z" 形态，那是
//     driver 把文本解析回 time.Time 后的再序列化显示，不是落库形态；
//     要看真实落库文本必须 CAST(updated_at AS TEXT)。
//  2. SQLite 对带偏移时间文本做字典序比较，不归一到时刻。
//  3. 由此得到恒定盲区模型：游标 time.Time 带 +08 location、行是 UTC
//     形态时，游标文本的钟面 = 真实时刻 + 8h，行按钟面与之比较，等价于
//     「每个同步 tick 之后固定 8 小时盲区，全天如此」：
//       行真实时刻距游标 >8h  → 必命中
//       行真实时刻晚于游标但 ≤8h → 必漏
//     不存在「过度包含」：比游标更旧的行任何形态下都不会误命中。
//     （禁止按 UTC 时段/跨日写用例——那会把错模型钉进仓库。）
//
// 两张脸在 store 层入口同形（都是「带 +08 location 的 time.Time 进
// UpdatedAfter」），故同一组断言覆盖两脸：
//   脸 A（我方为下游）：sync.go:534 syncStartTime := time.Now()（+08 容器）经
//     607/654/656 三处 Format(RFC3339) 写 redis 游标（绕过 NowFunc，落 "+08:00"
//     串）→ 回读 time.Parse 保留偏移 → dujiao_next.go:107 再 Format 发给上游。
//     修复：源头 syncStartTime 一处 .UTC()（sync.go:534），607/654/656 的 Format
//     与 dujiao_next.go:107 随之产出 UTC 形态串，无需逐处再改。
//   脸 B（我方为上游）：第三方下游的游标串进 upstream_catalog.go:104
//     time.Parse（保留对方偏移）→ query.go:141 ListForUpstreamSync →
//     product_store.go:99 after := *filter.UpdatedAfter 无归一 → 与我方
//     UTC 行字典序比。修复：product_store.go:99 加 after.UTC()。
//
// 断言分三段（item 686 分档口径）：
//   - TestListUpdatedAfterMixedFormsPinsBlindWindow  修复后回归护栏（名称保留
//     以对应 item 686 / PR #69 的缺陷锚；语义已从「钉住盲区」翻转为「钉住盲区
//     已关闭」）：比较侧修复（product_store.go:99 after.UTC()）落地后，≤8h 的
//     混形行不再被漏，期望从「漏」翻转为「命中」；>8h 命中 / 更旧行不误命中
//     两条不变。若归一被回退，+1min 会重新变「漏」，本测试即红。
//   - TestListUpdatedAfterUTCKeyRestoresHit          修复后形态（游标
//     .UTC()）必须命中，修复前后都应当绿。
//   - TestListUpdatedAfterSameFormNeverMisses        控制组：游标与存储
//     同形（都 UTC）时不漏，证明问题只在「混形」。
//
// 混形写入路径演示：
//   a. syncStyleCursor：sync.go:607/654/656 在 +08 容器的 Format 产物，
//      回读得 +08 location 游标（脸 A 形态）。
//   b. 裸 SQL datetime('utc') 写入：无偏移 UTC 文本，代表 CURRENT_TIMESTAMP
//      / 外部工具路径，与 +08 游标同样构成混形盲区。
// ---------------------------------------------------------------------------

// newTZReproDB 建一个与生产 gormdb.InitDB 同形的库：同样的 glebarez/sqlite
// dialector + NowFunc=UTC（db.go:44）。不复用 setupProductStoreTest——
// 它没配 NowFunc，测的是假环境。
func newTZReproDB(t *testing.T) (*gorm.DB, *ProductStore) {
	t.Helper()
	dsn := "file:updated_after_tz_repro?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&cardsecretdomain.Secret{},
	); err != nil {
		t.Fatalf("migrate product/sku/secret failed: %v", err)
	}
	if err := db.Exec("DELETE FROM products").Error; err != nil {
		t.Fatalf("clear products failed: %v", err)
	}
	return db, NewProductStore(db)
}

// seedRowWithUpdatedAt 写一行商品并把 updated_at 钉到指定时刻（保留
// location，由驱动序列化决定文本形态）。
func seedRowWithUpdatedAt(t *testing.T, db *gorm.DB, slug string, updatedAt time.Time) uint {
	t.Helper()
	p := &productdomain.Product{
		CategoryID: 1,
		Slug:       slug,
		TitleJSON:  jsonmap.JSON{"zh-CN": "时区回归"},
	}
	if err := db.Create(p).Error; err != nil {
		t.Fatalf("seed product %s failed: %v", slug, err)
	}
	// Create 的 autoUpdateTime 会覆盖显式值，落库后用 UpdateColumn 钉回。
	if err := db.Model(&productdomain.Product{}).Where("id = ?", p.ID).
		UpdateColumn("updated_at", updatedAt).Error; err != nil {
		t.Fatalf("pin updated_at for %s failed: %v", slug, err)
	}
	return p.ID
}

// storedUpdatedAtText 读回 updated_at 原始文本，用于断言混形确实成立。
// CAST AS TEXT 防止驱动把偏移串解析回 time.Time 再序列化成 T/Z 形态。
func storedUpdatedAtText(t *testing.T, db *gorm.DB, id uint) string {
	t.Helper()
	var text string
	if err := db.Raw("SELECT CAST(updated_at AS TEXT) FROM products WHERE id = ?", id).Scan(&text).Error; err != nil {
		t.Fatalf("read raw updated_at failed: %v", err)
	}
	return text
}

// listHit reports whether the given cursor sees the slug.
func listHit(t *testing.T, repo *ProductStore, slug string, cursor time.Time) bool {
	t.Helper()
	rows, _, err := repo.List(productcontract.ListFilter{Page: 1, PageSize: 50, UpdatedAfter: &cursor})
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	for _, row := range rows {
		if row.Slug == slug {
			return true
		}
	}
	return false
}

// syncStyleCursor 造一个带 +08 location 的游标：修复前这是我方写侧
// （sync.go:534 源头 time.Now()，经 607/654/656 Format）的真实形态；修复后
// 我方游标变 UTC 形态，但第三方下游（脸 B）的游标仍是这种 foreign-offset
// 形态进 store，故仍需用它驱动断言。
func syncStyleCursor(t *testing.T, instant time.Time, loc *time.Location) time.Time {
	t.Helper()
	stored := instant.In(loc).Format(time.RFC3339)
	parsed, err := time.Parse(time.RFC3339, stored)
	if err != nil {
		t.Fatalf("parse sync-style cursor %q failed: %v", stored, err)
	}
	if _, offset := parsed.Zone(); offset != 8*60*60 {
		t.Fatalf("cursor must carry +08 zone to reproduce the mixed-form bug, got offset %d", offset)
	}
	return parsed
}

// TestListUpdatedAfterMixedFormsPinsBlindWindow 混形游标回归护栏（脸 B 形态：
// 混形游标直入 store 层；脸 A 回读后同形进入同一入口）。库行 UTC 形态
// （生产 NowFunc 所致）+ 游标 +08 形态（修复前 sync.go 写侧所致）。
// 比较侧修复（product_store.go:99 after.UTC()）已落地，游标进比较前被归一到
// UTC 形态，盲区关闭，期望为修复后行为：
//
//	行时刻 = 游标 + 1min（晚于游标且 ≤8h）→ 命中（修复前为漏，此处翻转）
//	行时刻 = 游标 + 9h （>8h）→ 命中
//	行时刻 = 游标 - 1h  → 不误命中（无过度包含）
//
// 归一若被回退，+1min 会重新变「漏」，本测试转红——即修复的回归护栏。
func TestListUpdatedAfterMixedFormsPinsBlindWindow(t *testing.T) {
	db, repo := newTZReproDB(t)

	cst := time.FixedZone("CST", 8*60*60)
	cursorInstant := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	cursor := syncStyleCursor(t, cursorInstant, cst)

	justAfterID := seedRowWithUpdatedAt(t, db, "changed-1min-after-cursor", cursorInstant.Add(time.Minute))
	_ = seedRowWithUpdatedAt(t, db, "changed-9h-after-cursor", cursorInstant.Add(9*time.Hour))
	_ = seedRowWithUpdatedAt(t, db, "older-than-cursor", cursorInstant.Add(-time.Hour))

	// 混形成立性：行文本必须带 UTC 偏移（+00:00 形态），游标串带 +08:00。
	if rowText := storedUpdatedAtText(t, db, justAfterID); !strings.Contains(rowText, "+00:00") {
		t.Fatalf("fixture must store UTC-offset-form text, got %q", rowText)
	}

	if !listHit(t, repo, "changed-1min-after-cursor", cursor) {
		t.Fatalf("REGRESSION: row 1min after a +08-form cursor was MISSED — the comparison-side fix (product_store.go:99 after.UTC()) is not normalizing the cursor; the 8h blind window is back")
	}
	if !listHit(t, repo, "changed-9h-after-cursor", cursor) {
		t.Fatalf("row 9h after cursor must be visible under a +08-form cursor")
	}
	if hit := listHit(t, repo, "older-than-cursor", cursor); hit {
		t.Fatalf("row older than cursor must never appear (no over-inclusion)")
	}
	t.Logf("post-fix: 1min-after row hit (blind window closed), 9h-after row hit, older row excluded (cursor=%s)", cursor.Format(time.RFC3339))
}

// TestListUpdatedAfterUTCKeyRestoresHit 修复后形态（写侧 sync.go .UTC() 或
// 比较侧归一）同一数据必须命中。修复前后都必须绿——修复验证锚。
func TestListUpdatedAfterUTCKeyRestoresHit(t *testing.T) {
	db, repo := newTZReproDB(t)

	cursorInstant := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	_ = seedRowWithUpdatedAt(t, db, "changed-1min-after-cursor", cursorInstant.Add(time.Minute))
	_ = seedRowWithUpdatedAt(t, db, "older-than-cursor", cursorInstant.Add(-time.Hour))

	// 同一条 sync.go 游标路径按修复后写法：写侧 .UTC() 后落 "+00:00" 形态。
	fixedCursorStr := cursorInstant.In(time.UTC).Format(time.RFC3339)
	if !strings.Contains(fixedCursorStr, "+00:00") && !strings.HasSuffix(fixedCursorStr, "Z") {
		t.Fatalf("fixed cursor fixture must be UTC-form, got %q", fixedCursorStr)
	}
	fixedCursor, err := time.Parse(time.RFC3339, fixedCursorStr)
	if err != nil {
		t.Fatalf("parse fixed cursor failed: %v", err)
	}
	if _, offset := fixedCursor.Zone(); offset != 0 {
		t.Fatalf("fixed cursor must be UTC, got offset %d", offset)
	}

	if !listHit(t, repo, "changed-1min-after-cursor", fixedCursor) {
		t.Fatalf("UTC-form cursor %s must see the row 1min after it (fix anchor)", fixedCursorStr)
	}
	if hit := listHit(t, repo, "older-than-cursor", fixedCursor); hit {
		t.Fatalf("older row must stay excluded under UTC cursor")
	}
}

// TestListUpdatedAfterSameFormNeverMisses 控制组：游标与存储同形（都 UTC
// 形态）时不漏，证明原缺陷只在「混形」，不是 UpdatedAfter 过滤本身坏了。
func TestListUpdatedAfterSameFormNeverMisses(t *testing.T) {
	db, repo := newTZReproDB(t)

	cursorInstant := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	_ = seedRowWithUpdatedAt(t, db, "changed-same-form", cursorInstant.Add(time.Minute))

	cursor := cursorInstant.In(time.UTC)
	if !listHit(t, repo, "changed-same-form", cursor) {
		t.Fatalf("same-form (UTC) cursor %s must see the row", cursor.Format(time.RFC3339))
	}
}

// TestListUpdatedAfterBareSQLRowsAlsoBlinded 混形写入路径 2（对照）：裸 SQL
// CURRENT_TIMESTAMP / datetime('utc') / 外部工具写入落成无偏移 UTC 文本
// （"2026-12-17 10:31:00"）。比较侧修复后游标进 store 前被归一到 UTC 形态，
// 与这类无偏移 UTC 文本同形，盲区关闭：≤8h 行命中、>8h 行命中。证明修复覆盖
// 所有写入形态（偏移串 / 无偏移串），不只是偏移串行。
func TestListUpdatedAfterBareSQLRowsAlsoBlinded(t *testing.T) {
	db, repo := newTZReproDB(t)

	cst := time.FixedZone("CST", 8*60*60)
	cursorInstant := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	cursor := syncStyleCursor(t, cursorInstant, cst)

	// 裸 SQL 写入无偏移 UTC 文本。datetime(?, 'utc') 把输入串原样当 UTC
	// 钟面输出无偏移文本（"2026-12-17 10:31:00"），等价于 CURRENT_TIMESTAMP
	// 形态；入参直接给钟面串，不经驱动 time.Time 绑定。
	seedBare := func(slug string, utcWallClock string) uint {
		t.Helper()
		p := &productdomain.Product{CategoryID: 1, Slug: slug, TitleJSON: jsonmap.JSON{"zh-CN": "时区回归"}}
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed bare-sql row %s failed: %v", slug, err)
		}
		if err := db.Exec(
			"UPDATE products SET updated_at = datetime(?) WHERE id = ?",
			utcWallClock, p.ID,
		).Error; err != nil {
			t.Fatalf("bare sql update failed: %v", err)
		}
		return p.ID
	}
	// 行真实时刻 = UTC 钟面 10:31:00（游标 +1min）与 19:30:00（游标 +9h）。
	justAfterID := seedBare("bare-1min-after", "2026-12-17 10:31:00")
	_ = seedBare("bare-9h-after", "2026-12-17 19:30:00")

	if bareText := storedUpdatedAtText(t, db, justAfterID); strings.Contains(bareText, "+") {
		t.Fatalf("bare-SQL row must be offset-free UTC text, got %q", bareText)
	}

	if !listHit(t, repo, "bare-1min-after", cursor) {
		t.Fatalf("REGRESSION: offset-free row 1min after a +08-form cursor was MISSED — cursor normalization (product_store.go:99 after.UTC()) is not covering offset-free UTC text rows")
	}
	if !listHit(t, repo, "bare-9h-after", cursor) {
		t.Fatalf("offset-free row 9h after cursor must be visible under +08-form cursor")
	}
	t.Logf("post-fix: offset-free rows hit under a normalized cursor (both ≤8h and >8h)")
}
