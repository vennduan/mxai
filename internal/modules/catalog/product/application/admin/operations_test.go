package productadmin

import (
	"errors"
	"testing"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/shopspring/decimal"
)

func TestAdminServiceDeleteStopsBeforeTransactionWhenStockExists(t *testing.T) {
	transactions := &unitOfWorkStub{}
	service := NewAdminService(Options{
		Products:     &productRepositoryStub{product: &productdomain.Product{ID: 7}},
		CardSecrets:  stockRepositoryStub{available: 1},
		Orders:       orderRepositoryStub{},
		Transactions: transactions,
	})

	if err := service.Delete("7"); !errors.Is(err, productcontract.ErrProductHasStock) {
		t.Fatalf("expected product stock error, got %v", err)
	}
	if transactions.called {
		t.Fatal("delete transaction must not start while card-secret stock exists")
	}
}

func TestAdminServiceDeleteUsesAllCascadePorts(t *testing.T) {
	deleted := make(map[string]int)
	repositories := DeleteRepositories{
		Products:          productDeleteStub{deleted: deleted},
		CardSecrets:       productRelationDeleteStub{name: "card_secrets", deleted: deleted},
		CardSecretBatches: productRelationDeleteStub{name: "card_secret_batches", deleted: deleted},
		SKUs:              productRelationDeleteStub{name: "skus", deleted: deleted},
		MemberLevelPrices: productRelationDeleteStub{name: "member_level_prices", deleted: deleted},
		UserPrices:        productRelationDeleteStub{name: "user_prices", deleted: deleted},
		Carts:             productRelationDeleteStub{name: "carts", deleted: deleted},
		ProductMappings:   productMappingDeleteStub{deleted: deleted},
	}
	transactions := &unitOfWorkStub{repositories: repositories}
	service := NewAdminService(Options{
		Products:     &productRepositoryStub{product: &productdomain.Product{ID: 9}},
		CardSecrets:  stockRepositoryStub{},
		Orders:       orderRepositoryStub{},
		Transactions: transactions,
	})

	if err := service.Delete("9"); err != nil {
		t.Fatalf("delete product failed: %v", err)
	}
	if !transactions.called {
		t.Fatal("expected cascade to run inside the unit of work")
	}
	for _, name := range []string{"product", "card_secrets", "card_secret_batches", "skus", "member_level_prices", "user_prices", "carts", "product_mappings"} {
		if deleted[name] != 1 {
			t.Errorf("expected %s delete once, got %d", name, deleted[name])
		}
	}
}

func TestAdminServiceQuickUpdateValidatesActivationCategory(t *testing.T) {
	products := &productRepositoryStub{product: &productdomain.Product{ID: 11, CategoryID: 3}}
	service := NewAdminService(Options{
		Products:   products,
		Categories: categoryRepositoryStub{categories: map[string]*categorydomain.Category{"5": {ID: 5, IsActive: true}}},
	})

	updated, err := service.QuickUpdate("11", map[string]interface{}{
		"category_id": float64(5),
		"is_active":   true,
	})
	if err != nil {
		t.Fatalf("quick update failed: %v", err)
	}
	if updated == nil || products.quickUpdates != 1 {
		t.Fatalf("expected one persisted quick update, got product=%+v updates=%d", updated, products.quickUpdates)
	}

	_, err = service.QuickUpdate("11", map[string]interface{}{
		"category_id": 5.5,
		"is_active":   true,
	})
	if !errors.Is(err, productcontract.ErrProductCategoryInvalid) {
		t.Fatalf("expected invalid category error, got %v", err)
	}
	if products.quickUpdates != 1 {
		t.Fatalf("invalid category must not be persisted, got %d updates", products.quickUpdates)
	}
}

func TestAdminServiceUpdateWholesalePricesCanonicalizesSKU(t *testing.T) {
	products := &productRepositoryStub{adminProduct: &productdomain.Product{
		ID: 13,
		SKUs: []productdomain.ProductSKU{{
			ID:       21,
			SKUCode:  "SKU-A",
			IsActive: true,
		}},
	}}
	service := NewAdminService(Options{Products: products})

	updated, err := service.UpdateWholesalePrices("13", []productdomain.WholesalePriceInput{{
		SKUCode:     "SKU-A",
		MinQuantity: 5,
		UnitPrice:   decimal.NewFromInt(80),
	}})
	if err != nil {
		t.Fatalf("update wholesale prices failed: %v", err)
	}
	if updated == nil || products.quickUpdates != 1 {
		t.Fatalf("expected one persisted wholesale update, got product=%+v updates=%d", updated, products.quickUpdates)
	}
	tiers, ok := products.lastFields["wholesale_prices"].(productdomain.WholesalePriceTiers)
	if !ok || len(tiers) != 1 {
		t.Fatalf("expected one normalized wholesale tier, got %#v", products.lastFields["wholesale_prices"])
	}
	if tiers[0].SKUID != 21 || tiers[0].SKUCode != "SKU-A" {
		t.Fatalf("expected canonical SKU identity, got %+v", tiers[0])
	}
	if len(products.lastFields) != 1 {
		t.Fatalf("wholesale update must only touch one field, got %+v", products.lastFields)
	}
}

type productRepositoryStub struct {
	product      *productdomain.Product
	adminProduct *productdomain.Product
	quickUpdates int
	lastFields   map[string]interface{}
}

func (repository *productRepositoryStub) GetByID(string) (*productdomain.Product, error) {
	return repository.product, nil
}

func (repository *productRepositoryStub) GetAdminByID(string) (*productdomain.Product, error) {
	return repository.adminProduct, nil
}

func (repository *productRepositoryStub) QuickUpdate(_ string, fields map[string]interface{}) error {
	repository.quickUpdates++
	repository.lastFields = fields
	if tiers, ok := fields["wholesale_prices"].(productdomain.WholesalePriceTiers); ok && repository.adminProduct != nil {
		repository.adminProduct.WholesalePrices = tiers
	}
	return nil
}

type categoryRepositoryStub struct {
	categories map[string]*categorydomain.Category
	children   map[string]int64
}

func (repository categoryRepositoryStub) GetByID(id string) (*categorydomain.Category, error) {
	return repository.categories[id], nil
}

func (repository categoryRepositoryStub) CountChildren(id string) (int64, error) {
	return repository.children[id], nil
}

type stockRepositoryStub struct {
	available int64
	reserved  int64
}

func (repository stockRepositoryStub) CountAvailable(uint, uint) (int64, error) {
	return repository.available, nil
}

func (repository stockRepositoryStub) CountReserved(uint, uint) (int64, error) {
	return repository.reserved, nil
}

type orderRepositoryStub struct {
	count int64
}

func (repository orderRepositoryStub) CountOrderItemsByProduct(uint) (int64, error) {
	return repository.count, nil
}

type unitOfWorkStub struct {
	repositories DeleteRepositories
	called       bool
}

func (unit *unitOfWorkStub) WithinTransaction(fn func(DeleteRepositories) error) error {
	unit.called = true
	return fn(unit.repositories)
}

type productDeleteStub struct {
	deleted map[string]int
}

func (repository productDeleteStub) Delete(string) error {
	repository.deleted["product"]++
	return nil
}

type productRelationDeleteStub struct {
	name    string
	deleted map[string]int
}

func (repository productRelationDeleteStub) DeleteByProduct(uint) error {
	repository.deleted[repository.name]++
	return nil
}

type productMappingDeleteStub struct {
	deleted map[string]int
}

func (repository productMappingDeleteStub) DeleteByLocalProduct(uint) error {
	repository.deleted["product_mappings"]++
	return nil
}

// purgeCall 记录一次派生档清理的入参。
type purgeCall struct {
	urls   []string
	dryRun bool
}

// derivedTierPurgerStub 实现 DerivedTierPurger，记录调用并可返回预设错误。
// order 非空时，把 "purge" 追加进去，用于断言清理发生在事务提交之后。
type derivedTierPurgerStub struct {
	calls   []purgeCall
	err     error
	targets []string
	order   *[]string
}

func (p *derivedTierPurgerStub) CleanDerivedTiers(originalURLs []string, dryRun bool) ([]string, error) {
	p.calls = append(p.calls, purgeCall{urls: append([]string(nil), originalURLs...), dryRun: dryRun})
	if p.order != nil {
		*p.order = append(*p.order, "purge")
	}
	if p.err != nil {
		return nil, p.err
	}
	return p.targets, nil
}

// recordingUnitOfWorkStub 在事务闭包执行时把 "tx" 记进 order，用于验证 purge 在其后。
type recordingUnitOfWorkStub struct {
	repositories DeleteRepositories
	order        *[]string
	err          error
}

func (unit *recordingUnitOfWorkStub) WithinTransaction(fn func(DeleteRepositories) error) error {
	if unit.order != nil {
		*unit.order = append(*unit.order, "tx")
	}
	if err := fn(unit.repositories); err != nil {
		return err
	}
	return unit.err
}

func deleteRepositoriesStub() DeleteRepositories {
	return DeleteRepositories{
		Products:          productDeleteStub{deleted: make(map[string]int)},
		CardSecrets:       productRelationDeleteStub{name: "card_secrets", deleted: make(map[string]int)},
		CardSecretBatches: productRelationDeleteStub{name: "card_secret_batches", deleted: make(map[string]int)},
		SKUs:              productRelationDeleteStub{name: "skus", deleted: make(map[string]int)},
		MemberLevelPrices: productRelationDeleteStub{name: "member_level_prices", deleted: make(map[string]int)},
		UserPrices:        productRelationDeleteStub{name: "user_prices", deleted: make(map[string]int)},
		Carts:             productRelationDeleteStub{name: "carts", deleted: make(map[string]int)},
		ProductMappings:   productMappingDeleteStub{deleted: make(map[string]int)},
	}
}

// TestAdminServiceDeletePurgesDerivedTiersAfterCommit 软删成功后，用商品自己的图片 URL 清理派生档，
// 且清理发生在事务提交之后（不在事务内碰文件系统）。
func TestAdminServiceDeletePurgesDerivedTiersAfterCommit(t *testing.T) {
	order := []string{}
	purger := &derivedTierPurgerStub{order: &order}
	service := NewAdminService(Options{
		Products: &productRepositoryStub{product: &productdomain.Product{
			ID:     21,
			Images: []string{"/uploads/product/2026/12/aaa.jpg", "/uploads/product/2026/12/bbb.png"},
		}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub(), order: &order},
		DerivedPurger: purger,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: true},
	})

	if err := service.Delete("21"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(purger.calls) != 1 {
		t.Fatalf("purger calls = %d, want 1", len(purger.calls))
	}
	if got := purger.calls[0].urls; len(got) != 2 || got[0] != "/uploads/product/2026/12/aaa.jpg" || got[1] != "/uploads/product/2026/12/bbb.png" {
		t.Fatalf("purger received wrong URLs: %v", got)
	}
	if purger.calls[0].dryRun {
		t.Fatal("dryRun must be false when purge dry-run is disabled")
	}
	// 顺序：先事务提交，再清理。
	if len(order) != 2 || order[0] != "tx" || order[1] != "purge" {
		t.Fatalf("purge must run after the delete transaction, order = %v", order)
	}
}

// TestAdminServiceDeletePurgeDryRunPassesFlag dry-run 开关透传给 purger。
func TestAdminServiceDeletePurgeDryRunPassesFlag(t *testing.T) {
	purger := &derivedTierPurgerStub{}
	service := NewAdminService(Options{
		Products:      &productRepositoryStub{product: &productdomain.Product{ID: 22, Images: []string{"/uploads/product/a.jpg"}}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub()},
		DerivedPurger: purger,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: true, DryRun: true},
	})
	if err := service.Delete("22"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(purger.calls) != 1 || !purger.calls[0].dryRun {
		t.Fatalf("expected one dry-run purge, got %+v", purger.calls)
	}
}

// TestAdminServiceDeleteSkipsPurgeWhenDisabled 关闭清理 / 未装配 purger / 无图片时都不调用清理。
func TestAdminServiceDeleteSkipsPurgeWhenDisabled(t *testing.T) {
	// 关闭开关。
	purger := &derivedTierPurgerStub{}
	disabled := NewAdminService(Options{
		Products:      &productRepositoryStub{product: &productdomain.Product{ID: 23, Images: []string{"/uploads/product/a.jpg"}}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub()},
		DerivedPurger: purger,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: false},
	})
	if err := disabled.Delete("23"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(purger.calls) != 0 {
		t.Fatalf("purge must be skipped when disabled, got %d calls", len(purger.calls))
	}

	// 无图片：即便启用也不调用（空操作）。
	purger2 := &derivedTierPurgerStub{}
	noImages := NewAdminService(Options{
		Products:      &productRepositoryStub{product: &productdomain.Product{ID: 24}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub()},
		DerivedPurger: purger2,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: true},
	})
	if err := noImages.Delete("24"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if len(purger2.calls) != 0 {
		t.Fatalf("purge must be skipped when product has no images, got %d calls", len(purger2.calls))
	}
}

// TestAdminServiceDeletePurgeFailureDoesNotFailDelete 清理失败不能让已成功的软删变成失败。
func TestAdminServiceDeletePurgeFailureDoesNotFailDelete(t *testing.T) {
	order := []string{}
	purger := &derivedTierPurgerStub{err: errors.New("disk gone"), order: &order}
	service := NewAdminService(Options{
		Products:      &productRepositoryStub{product: &productdomain.Product{ID: 25, Images: []string{"/uploads/product/a.jpg"}}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub(), order: &order},
		DerivedPurger: purger,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: true},
	})
	if err := service.Delete("25"); err != nil {
		t.Fatalf("delete must still succeed when purge fails, got: %v", err)
	}
	if len(purger.calls) != 1 {
		t.Fatalf("purger should have been attempted once, got %d", len(purger.calls))
	}
}

// TestAdminServiceDeleteSkipsPurgeWhenTransactionFails 事务失败时不得清理（商品没删成功就不该删图档）。
func TestAdminServiceDeleteSkipsPurgeWhenTransactionFails(t *testing.T) {
	purger := &derivedTierPurgerStub{}
	service := NewAdminService(Options{
		Products:      &productRepositoryStub{product: &productdomain.Product{ID: 26, Images: []string{"/uploads/product/a.jpg"}}},
		CardSecrets:   stockRepositoryStub{},
		Orders:        orderRepositoryStub{},
		Transactions:  &recordingUnitOfWorkStub{repositories: deleteRepositoriesStub(), err: errors.New("boom")},
		DerivedPurger: purger,
		PurgeOpts:     DerivedTierPurgeOptions{Enabled: true},
	})
	if err := service.Delete("26"); err == nil {
		t.Fatal("delete must surface the transaction error")
	}
	if len(purger.calls) != 0 {
		t.Fatalf("purge must not run when the delete transaction failed, got %d calls", len(purger.calls))
	}
}
