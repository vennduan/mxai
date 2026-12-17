package application

import (
	"context"
	"errors"
	"testing"
	"time"

	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/upstream"

	"github.com/shopspring/decimal"
)

// fakeSettingsProvider 以固定同步间隔实现 SettingsProvider。
type fakeSettingsProvider struct {
	interval time.Duration
}

func (f fakeSettingsProvider) GetUpstreamSyncConfig(fallbackInterval string) (settingsintegration.UpstreamSyncConfig, error) {
	cfg := settingsintegration.DefaultUpstreamSyncConfig()
	cfg.IntervalMinutes = int(f.interval / time.Minute)
	return cfg, nil
}

func (f fakeSettingsProvider) GetUpstreamSyncInterval(fallbackInterval string) (time.Duration, error) {
	return f.interval, nil
}

func TestComputeFullSyncIntervalFloorsAt24h(t *testing.T) {
	svc := &Service{settings: fakeSettingsProvider{interval: 5 * time.Minute}}

	// 5m 同步间隔 × 3 = 15m < 24h，期望落到 24h floor
	got := svc.computeFullSyncInterval()
	if got != fullSyncIntervalFloor {
		t.Fatalf("expected floor=24h, got %v", got)
	}
}

func TestComputeFullSyncIntervalScalesWithLongInterval(t *testing.T) {
	svc := &Service{settings: fakeSettingsProvider{interval: 12 * time.Hour}}

	// 12h * 3 = 36h，应使用 scaled 值
	got := svc.computeFullSyncInterval()
	want := 36 * time.Hour
	if got != want {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestComputeFullSyncIntervalWithoutSettings(t *testing.T) {
	svc := &Service{}
	got := svc.computeFullSyncInterval()
	if got != fullSyncIntervalFloor {
		t.Fatalf("expected floor when settings=nil, got %v", got)
	}
}

// failingCategoryAdapter 让分类接口直接报错，商品接口正常返回。
type failingCategoryAdapter struct {
	upstream.Adapter
	product *upstream.UpstreamProduct
}

func (a failingCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return nil, errors.New("upstream category endpoint timed out")
}

func (a failingCategoryAdapter) GetProduct(_ context.Context, _ uint) (*upstream.UpstreamProduct, error) {
	return a.product, nil
}

type staticConnectionProvider struct {
	conn    *siteconnectiondomain.Connection
	adapter upstream.Adapter
}

func (p staticConnectionProvider) GetByID(_ uint) (*siteconnectiondomain.Connection, error) {
	return p.conn, nil
}

func (p staticConnectionProvider) GetAdapter(_ *siteconnectiondomain.Connection) (upstream.Adapter, error) {
	return p.adapter, nil
}

type staticMappingRepo struct {
	mappingcontract.MappingRepository
	mapping *mappingdomain.Mapping
}

func (r staticMappingRepo) GetByID(_ uint) (*mappingdomain.Mapping, error) {
	return r.mapping, nil
}

func (r staticMappingRepo) Update(_ *mappingdomain.Mapping) error {
	return nil
}

// recordingSKURepo 记录被写回的 SKU，用来断言价格没被动过。
type recordingSKURepo struct {
	mappingcontract.SKURepository
	updates []*productdomain.ProductSKU
}

func (r *recordingSKURepo) Update(item *productdomain.ProductSKU) error {
	copied := *item
	r.updates = append(r.updates, &copied)
	return nil
}

func (r *recordingSKURepo) GetByID(_ uint) (*productdomain.ProductSKU, error) {
	return &productdomain.ProductSKU{ID: 1, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))}, nil
}

// 分类接口报错时，已启用自动同步价格的商品售价必须保持不变。
// 这是修复前最危险的行为：拿不到父分类就退回连接默认加价（可能是 0%），
// 把「父分类 +50%」的商品按成本价写回数据库。
// 同时不能返回错误：库存同步与上下架判断必须照常进行（与 SyncConnectionStock 一致）。
func TestSyncProductKeepsPriceWhenCategoryTreeUnavailable(t *testing.T) {
	markups := jsonmap.JSON{"1": float64(50)}
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    markups,
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := failingCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:          20,
		CategoryID:  2, // 自身没配加价，需要向父分类 1 继承 50%
		IsActive:    true,
		PriceAmount: "10",
	}}
	skus := &recordingSKURepo{}
	svc := &Service{
		mappings:    staticMappingRepo{mapping: mapping},
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        skus,
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("category tree failure must not abort the sync, got %v", err)
	}
	if len(skus.updates) != 0 {
		t.Fatalf("price must not be written when the category tree is unavailable, got %d SKU updates", len(skus.updates))
	}
}

// 分类接口报错时，上游已下架的商品仍要被停用——这一步不能因为拿不到分类树而被跳过。
func TestSyncProductStillMarksInactiveWhenCategoryTreeUnavailable(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    jsonmap.JSON{"1": float64(50)},
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := failingCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:         20,
		CategoryID: 2,
		IsActive:   false,
	}}
	mappings := &recordingMappingRepo{mapping: mapping}
	svc := &Service{
		mappings:    mappings,
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        &recordingSKURepo{},
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("inactive product must be handled even without a category tree, got %v", err)
	}
	if mapping.UpstreamStatus != mappingdomain.UpstreamStatusInactive {
		t.Fatalf("upstream status = %q, want inactive", mapping.UpstreamStatus)
	}
}

// 关闭「自动同步价格」时，上游新增的 SKU 仍要按父分类的加价建出来，
// 不能按连接默认加价（这里是 0%）写成一个错价的已上架 SKU。
func TestSyncProductNewSKUUsesParentCategoryMarkupWhenAutoSyncDisabled(t *testing.T) {
	// 父分类 1 配 50%，分类 2 没配；商品属于分类 2。
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    jsonmap.JSON{"1": float64(50)},
		AutoSyncPrice:      false,
		PriceRoundingMode:  "none",
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := &parentCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:          20,
		CategoryID:  2,
		IsActive:    true,
		PriceAmount: "10",
		SKUs:        []upstream.UpstreamSKU{{ID: 99, SKUCode: "NEW", PriceAmount: "10", IsActive: true}},
	}}
	skus := &creatingSKURepo{}
	svc := &Service{
		mappings:    staticMappingRepo{mapping: mapping},
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        skus,
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	if len(skus.created) != 1 {
		t.Fatalf("expected the new SKU to be created, got %d", len(skus.created))
	}
	// 成本 10 × (1 + 50%) = 15
	if got := skus.created[0].PriceAmount.String(); got != "15.00" {
		t.Fatalf("new SKU price = %s, want 15.00 (parent category markup 50%%)", got)
	}
}

// parentCategoryAdapter 返回「分类 2 的父分类是 1」的分类树，商品接口正常返回。
type parentCategoryAdapter struct {
	upstream.Adapter
	product *upstream.UpstreamProduct
}

func (a *parentCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{
		Supported: true,
		Categories: []upstream.UpstreamCategory{
			{ID: 1, Name: jsonmap.JSON{"zh-CN": "游戏"}},
			{ID: 2, ParentID: 1, Name: jsonmap.JSON{"zh-CN": "子类"}},
		},
	}, nil
}

func (a *parentCategoryAdapter) GetProduct(_ context.Context, _ uint) (*upstream.UpstreamProduct, error) {
	return a.product, nil
}

// creatingSKURepo 记录被创建的新 SKU。
type creatingSKURepo struct {
	mappingcontract.SKURepository
	created []*productdomain.ProductSKU
}

func (r *creatingSKURepo) Create(item *productdomain.ProductSKU) error {
	copied := *item
	copied.ID = uint(len(r.created) + 100)
	r.created = append(r.created, &copied)
	return nil
}

func (r *creatingSKURepo) GetByID(_ uint) (*productdomain.ProductSKU, error) {
	return nil, nil
}

// recordingSKUMappingRepo 接受新映射写入，不关心内容。
type recordingSKUMappingRepo struct {
	mappingcontract.SKUMappingRepository
}

func (r *recordingSKUMappingRepo) ListByProductMapping(_ uint) ([]mappingdomain.SKUMapping, error) {
	return nil, nil
}

func (r *recordingSKUMappingRepo) Create(_ *mappingdomain.SKUMapping) error {
	return nil
}

// staticProductRepo 返回一个固定的本地商品，供 SyncProduct 走完商品同步阶段。
type staticProductRepo struct {
	mappingcontract.ProductRepository
}

func (staticProductRepo) GetByID(_ string) (*productdomain.Product, error) {
	return &productdomain.Product{ID: 10}, nil
}

func (staticProductRepo) Update(_ *productdomain.Product) error {
	return nil
}

// recordingMappingRepo 把映射状态更新记录下来。
type recordingMappingRepo struct {
	mappingcontract.MappingRepository
	mapping *mappingdomain.Mapping
}

func (r *recordingMappingRepo) GetByID(_ uint) (*mappingdomain.Mapping, error) {
	return r.mapping, nil
}

func (r *recordingMappingRepo) Update(item *mappingdomain.Mapping) error {
	r.mapping = item
	return nil
}

// unsupportedCategoryAdapter 模拟分类接口 404：适配器返回 Supported=false 的空列表而不是错误。
type unsupportedCategoryAdapter struct{ upstream.Adapter }

func (unsupportedCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{Supported: false}, nil
}

// 配了分类加价时，「上游不支持分类」不能当成一棵空树，否则子分类商品会按默认加价改价。
func TestUpstreamCategoryParentsRejectsUnsupportedUpstream(t *testing.T) {
	conn := &siteconnectiondomain.Connection{ID: 1, CategoryMarkups: jsonmap.JSON{"1": float64(50)}}
	if _, ok := (&Service{}).upstreamCategoryParents(context.Background(), unsupportedCategoryAdapter{}, conn); ok {
		t.Fatal("expected ok=false when upstream does not support categories")
	}
}

// ---------------------------------------------------------------------------
// 上游 v1.6.2 f17afdd2 对应场景（item 686，测试 10）的 Go 侧回归锚：
// 自动交付商品的「无限库存」标记（-1）在我方同步链路上必须原样保留。
//
// 上游 f17afdd2 是纯前端修复：它修的是 user SPA 把 auto_stock_available=-1
// 用 normalizeStockNumber 截成 0、结算误报售罄的那条链。commit message
// 写的是「保留上游自动交付商品的无限库存标记」——标记来自上游商品接口的
// stock_quantity=-1（我方 adapter 已有此约定，见
// internal/upstream/adapter.go:104 `StockQuantity int // 实际可用库存（-1=无限）`）。
//
// 本文件钉住「Go 侧不丢标记」这条契约：
//   - sync 落库后 sku_mappings.upstream_stock 必须仍是 -1（不是 0）；
//   - 新建映射同样必须是 -1；
//   - 下单前库存兜底 EnsureUpstreamStockForOrder 必须把 -1 视为无限库存
//     （不因 stock=0+无限 而判售罄），而真正的 0 仍必须被拒。
// 上游 -1 语义一旦在 Go 侧被改坏，前端修复也无从谈起——所以这层要有锚。
//
// 结论定位（供 item 686 决策参考）：Go 侧链路本身是通的，
// 「误报售罄」发生在前端快照链（frontend/user/tests/cartAutoStockUnlimited.test.ts
// 已钉住四处截断）。若要给「上游是否可能返回 0+无限」补证据，
// 应补在 upstream adapter 的接口契约测试里，而不是在这里。
// ---------------------------------------------------------------------------

// stockAdapter 返回指定库存量的上游自动交付商品。
type stockAdapter struct {
	upstream.Adapter
	product *upstream.UpstreamProduct
}

func (a stockAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{Supported: false}, nil
}

func (a stockAdapter) GetProduct(_ context.Context, _ uint) (*upstream.UpstreamProduct, error) {
	return a.product, nil
}

// capturingSKUMappingRepo 记录同步写入的 SKU 映射（含 UpstreamStock）。
type capturingSKUMappingRepo struct {
	mappingcontract.SKUMappingRepository
	existing []mappingdomain.SKUMapping
	created  []mappingdomain.SKUMapping
}

func (r *capturingSKUMappingRepo) ListByProductMapping(_ uint) ([]mappingdomain.SKUMapping, error) {
	return r.existing, nil
}

func (r *capturingSKUMappingRepo) Create(mapping *mappingdomain.SKUMapping) error {
	copied := *mapping
	r.created = append(r.created, copied)
	return nil
}

func (r *capturingSKUMappingRepo) Update(mapping *mappingdomain.SKUMapping) error {
	copied := *mapping
	for i := range r.existing {
		if r.existing[i].ID == copied.ID {
			r.existing[i] = copied
		}
	}
	return nil
}

func (r *capturingSKUMappingRepo) GetByLocalSKUID(skuID uint) (*mappingdomain.SKUMapping, error) {
	for i := range r.existing {
		if r.existing[i].LocalSKUID == skuID {
			found := r.existing[i]
			return &found, nil
		}
	}
	return nil, nil
}

// staticSKURepo 提供一个固定的本地 SKU（价格字段用于改价路径）。
type staticSKURepo struct {
	mappingcontract.SKURepository
	sku *productdomain.ProductSKU
}

func (r *staticSKURepo) GetByID(_ uint) (*productdomain.ProductSKU, error) {
	return r.sku, nil
}

func (r *staticSKURepo) Update(_ *productdomain.ProductSKU) error { return nil }

func (r *staticSKURepo) Create(_ *productdomain.ProductSKU) error { return nil }

// upstreamAutoProduct 构造上游自动交付商品：SKU 的 StockQuantity 由参数给出
// （-1 = 上游约定的无限库存）。
func upstreamAutoProduct(stockQuantity int) *upstream.UpstreamProduct {
	return &upstream.UpstreamProduct{
		ID:          20,
		CategoryID:  2,
		IsActive:    true,
		PriceAmount: "10",
		SKUs: []upstream.UpstreamSKU{{
			ID:            99,
			SKUCode:       "AUTO-UNLIMITED",
			PriceAmount:   "10",
			StockQuantity: stockQuantity,
			IsActive:      true,
		}},
	}
}

// newSyncService 搭一个够跑 SyncProduct 的 Service（自动同步价格关闭）。
func newSyncService(conn *siteconnectiondomain.Connection, adapter upstream.Adapter, skuMappings mappingcontract.SKUMappingRepository, skus mappingcontract.SKURepository) *Service {
	mapping := &mappingdomain.Mapping{
		ID:                      1,
		ConnectionID:            1,
		LocalProductID:          10,
		UpstreamProductID:       20,
		UpstreamFulfillmentType: "auto",
	}
	return &Service{
		mappings:    staticMappingRepo{mapping: mapping},
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        skus,
		skuMappings: skuMappings,
	}
}

// TestSyncProductPreservesUnlimitedUpstreamStock 上游 SKU 报告无限库存（-1）
// 时，同步落库的 sku_mappings.upstream_stock 必须仍是 -1。
// 若被归零，下游前端会把「无限库存」当成「库存 0」而误报售罄
// （前端截断链见 frontend/user/tests/cartAutoStockUnlimited.test.ts）。
func TestSyncProductPreservesUnlimitedUpstreamStock(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		AutoSyncPrice:      false,
	}
	skuMappings := &capturingSKUMappingRepo{
		existing: []mappingdomain.SKUMapping{{
			ID:               1,
			ProductMappingID: 1,
			LocalSKUID:       1,
			UpstreamSKUID:    99,
			UpstreamIsActive: true,
			UpstreamStock:    5,
		}},
	}
	svc := newSyncService(conn, stockAdapter{product: upstreamAutoProduct(-1)}, skuMappings, &staticSKURepo{sku: &productdomain.ProductSKU{
		ID:          1,
		ProductID:   10,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
	}})

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	if len(skuMappings.existing) != 1 {
		t.Fatalf("expected one sku mapping, got %d", len(skuMappings.existing))
	}
	if got := skuMappings.existing[0].UpstreamStock; got != -1 {
		t.Fatalf("upstream unlimited stock (-1) must survive sync, got %d", got)
	}
}

// TestSyncProductCreatesUnlimitedStockMapping 上游新增 SKU 且为无限库存时，
// 新建的 sku_mappings.upstream_stock 同样必须是 -1。
func TestSyncProductCreatesUnlimitedStockMapping(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		AutoSyncPrice:      false,
	}
	skuMappings := &capturingSKUMappingRepo{}
	svc := newSyncService(conn, stockAdapter{product: upstreamAutoProduct(-1)}, skuMappings, &creatingSKURepo{})

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	if len(skuMappings.created) != 1 {
		t.Fatalf("expected one created sku mapping, got %d", len(skuMappings.created))
	}
	if got := skuMappings.created[0].UpstreamStock; got != -1 {
		t.Fatalf("new sku mapping upstream stock must be -1 (unlimited), got %d", got)
	}
}

// fakePreOrderCheckSettings 只实现下单前库存检查开关。
type fakePreOrderCheckSettings struct {
	mappingcontract.SettingsProvider
	enabled bool
}

func (f fakePreOrderCheckSettings) GetUpstreamSyncConfig(_ string) (settingsintegration.UpstreamSyncConfig, error) {
	cfg := settingsintegration.DefaultUpstreamSyncConfig()
	cfg.PreOrderStockCheckEnabled = f.enabled
	return cfg, nil
}

// TestEnsureUpstreamStockForOrderTreatsUnlimitedAsAvailable 下单前库存兜底：
// 映射库存为 -1（无限库存）时必须放行，不能判成「库存不足/售罄」。
// 这是「无限库存被误判售罄」在 Go 侧的最后一道闸门。
func TestEnsureUpstreamStockForOrderTreatsUnlimitedAsAvailable(t *testing.T) {
	skuMappings := &capturingSKUMappingRepo{
		existing: []mappingdomain.SKUMapping{{
			ID:               1,
			ProductMappingID: 1,
			LocalSKUID:       1,
			UpstreamSKUID:    99,
			UpstreamIsActive: true,
			UpstreamStock:    -1,
		}},
	}
	svc := &Service{
		skuMappings: skuMappings,
		settings:    fakePreOrderCheckSettings{enabled: true},
	}

	if err := svc.EnsureUpstreamStockForOrder(1, 1); err != nil {
		t.Fatalf("unlimited stock must pass pre-order check, got %v", err)
	}
}

// TestEnsureUpstreamStockForOrderRejectsZeroStock 对照组：库存 0（真售罄）
// 必须仍然被拒——证明上一条不是因为检查被跳过。
func TestEnsureUpstreamStockForOrderRejectsZeroStock(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		AutoSyncPrice:      false,
	}
	skuMappings := &capturingSKUMappingRepo{
		existing: []mappingdomain.SKUMapping{{
			ID:               1,
			ProductMappingID: 1,
			LocalSKUID:       1,
			UpstreamSKUID:    99,
			UpstreamIsActive: true,
			UpstreamStock:    0,
		}},
	}
	svc := newSyncService(conn, stockAdapter{product: upstreamAutoProduct(0)}, skuMappings, &staticSKURepo{sku: &productdomain.ProductSKU{
		ID:          1,
		ProductID:   10,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
	}})
	svc.settings = fakePreOrderCheckSettings{enabled: true}

	err := svc.EnsureUpstreamStockForOrder(1, 1)
	if err == nil {
		t.Fatalf("zero stock must fail pre-order check")
	}
	if err != mappingcontract.ErrUpstreamStockInsufficient {
		t.Fatalf("expected ErrUpstreamStockInsufficient, got %v", err)
	}
}
