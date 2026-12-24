package application

import (
	"errors"
	"strconv"
	"testing"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/cart/contract"
	"github.com/dujiao-next/internal/modules/cart/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
)

// fakeCartRepo 是 contract.Repository 的内存实现，供服务层单测使用。
type fakeCartRepo struct {
	items map[string]*domain.Item
}

func newFakeCartRepo() *fakeCartRepo {
	return &fakeCartRepo{items: map[string]*domain.Item{}}
}

func fakeKey(productID, skuID uint) string {
	return strconv.FormatUint(uint64(productID), 10) + ":" + strconv.FormatUint(uint64(skuID), 10)
}

func (r *fakeCartRepo) ListByUser(userID uint) ([]contract.StoredItem, error) {
	items := make([]contract.StoredItem, 0, len(r.items))
	for _, item := range r.items {
		if item.UserID != userID {
			continue
		}
		copied := *item
		items = append(items, contract.StoredItem{Item: copied})
	}
	return items, nil
}

func (r *fakeCartRepo) Upsert(item *domain.Item) error {
	copied := *item
	r.items[fakeKey(item.ProductID, item.SKUID)] = &copied
	return nil
}

func (r *fakeCartRepo) DeleteByUserProductSKU(userID, productID, skuID uint) error {
	delete(r.items, fakeKey(productID, skuID))
	return nil
}

func (r *fakeCartRepo) ClearByUser(userID uint) error {
	for key, item := range r.items {
		if item.UserID == userID {
			delete(r.items, key)
		}
	}
	return nil
}

type fakeProductReader struct {
	products map[uint]*productdomain.Product
}

func (r *fakeProductReader) GetByID(id string) (*productdomain.Product, error) {
	parsed, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, err
	}
	return r.products[uint(parsed)], nil
}

type fakeSKUReader struct {
	skus map[uint]*productdomain.ProductSKU
}

func (r *fakeSKUReader) GetByID(id uint) (*productdomain.ProductSKU, error) {
	return r.skus[id], nil
}

func (r *fakeSKUReader) ListByProduct(productID uint, onlyActive bool) ([]productdomain.ProductSKU, error) {
	rows := make([]productdomain.ProductSKU, 0)
	for _, sku := range r.skus {
		if sku.ProductID != productID {
			continue
		}
		if onlyActive && !sku.IsActive {
			continue
		}
		rows = append(rows, *sku)
	}
	return rows, nil
}

func newManualServiceFixture(stockTotal int) (*Service, *fakeCartRepo, *productdomain.Product, *productdomain.ProductSKU) {
	product := &productdomain.Product{
		ID:              1,
		Slug:            "p1",
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
	}
	sku := &productdomain.ProductSKU{
		ID:               10,
		ProductID:        1,
		SKUCode:          "SKU-1",
		IsActive:         true,
		ManualStockTotal: stockTotal,
	}
	repo := newFakeCartRepo()
	svc := NewService(repo, &fakeProductReader{products: map[uint]*productdomain.Product{1: product}}, &fakeSKUReader{skus: map[uint]*productdomain.ProductSKU{10: sku}}, nil, nil)
	return svc, repo, product, sku
}

func TestMergeItemsSumsQuantityBySKU(t *testing.T) {
	svc, repo, _, sku := newManualServiceFixture(constants.ManualStockUnlimited)
	if err := svc.UpsertItem(UpsertItemInput{UserID: 7, ProductID: 1, SKUID: sku.ID, Quantity: 2}); err != nil {
		t.Fatalf("seed upsert failed: %v", err)
	}

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: sku.ID, Quantity: 3}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != MergeStatusMerged || results[0].Quantity != 5 {
		t.Fatalf("unexpected merge result: %+v", results)
	}
	if got := repo.items[fakeKey(1, sku.ID)].Quantity; got != 5 {
		t.Fatalf("cart quantity after merge = %d, want 5", got)
	}
}

func TestMergeItemsSkipsProductUnavailable(t *testing.T) {
	svc, repo, product, sku := newManualServiceFixture(constants.ManualStockUnlimited)
	product.IsActive = false

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: sku.ID, Quantity: 1}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != MergeStatusSkipped || results[0].Reason != MergeReasonProductUnavailable {
		t.Fatalf("unexpected merge result: %+v", results)
	}
	if len(repo.items) != 0 {
		t.Fatalf("expected no cart rows written, got %d", len(repo.items))
	}
}

func TestMergeItemsClampsMergedQuantityToAvailableStock(t *testing.T) {
	svc, repo, _, sku := newManualServiceFixture(3)
	if err := svc.UpsertItem(UpsertItemInput{UserID: 7, ProductID: 1, SKUID: sku.ID, Quantity: 1}); err != nil {
		t.Fatalf("seed upsert failed: %v", err)
	}

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: sku.ID, Quantity: 5}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	// 1 + 5 = 6 超过库存 3，收敛到 3。
	if len(results) != 1 || results[0].Status != MergeStatusMerged || results[0].Quantity != 3 {
		t.Fatalf("unexpected merge result: %+v", results)
	}
	if got := repo.items[fakeKey(1, sku.ID)].Quantity; got != 3 {
		t.Fatalf("cart quantity after merge = %d, want 3", got)
	}
}

func TestMergeItemsSkipsWhenStockAlreadyFullyConsumed(t *testing.T) {
	svc, repo, _, sku := newManualServiceFixture(2)
	if err := svc.UpsertItem(UpsertItemInput{UserID: 7, ProductID: 1, SKUID: sku.ID, Quantity: 2}); err != nil {
		t.Fatalf("seed upsert failed: %v", err)
	}

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: sku.ID, Quantity: 2}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != MergeStatusSkipped || results[0].Reason != MergeReasonStockInsufficient {
		t.Fatalf("unexpected merge result: %+v", results)
	}
	if got := repo.items[fakeKey(1, sku.ID)].Quantity; got != 2 {
		t.Fatalf("existing quantity should not shrink, got %d", got)
	}
}

func TestMergeItemsSkipsInvalidSKU(t *testing.T) {
	svc, _, _, _ := newManualServiceFixture(constants.ManualStockUnlimited)

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: 999, Quantity: 1}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != MergeStatusSkipped || results[0].Reason != MergeReasonSKUInvalid {
		t.Fatalf("unexpected merge result: %+v", results)
	}
}

func TestMergeItemsSkipsInvalidItem(t *testing.T) {
	svc, _, _, _ := newManualServiceFixture(constants.ManualStockUnlimited)

	results, err := svc.MergeItems(MergeItemsInput{UserID: 7, Items: []MergeItemInput{{ProductID: 1, SKUID: 10, Quantity: 0}}})
	if err != nil {
		t.Fatalf("merge failed: %v", err)
	}
	if len(results) != 1 || results[0].Status != MergeStatusSkipped || results[0].Reason != MergeReasonInvalidItem {
		t.Fatalf("unexpected merge result: %+v", results)
	}
}

// TestUpsertItemRejectsInsufficientManualStock 是「加购一次库存校验」的锚：
// 删掉 UpsertItem 里的 ManualSKUAvailable < Quantity 判断后本用例即失败。
func TestUpsertItemRejectsInsufficientManualStock(t *testing.T) {
	svc, repo, _, sku := newManualServiceFixture(1)

	err := svc.UpsertItem(UpsertItemInput{UserID: 7, ProductID: 1, SKUID: sku.ID, Quantity: 3})
	if !errors.Is(err, contract.ErrManualStockInsufficient) {
		t.Fatalf("expected ErrManualStockInsufficient, got %v", err)
	}
	if len(repo.items) != 0 {
		t.Fatalf("expected no cart rows written on rejected add, got %d", len(repo.items))
	}
}
