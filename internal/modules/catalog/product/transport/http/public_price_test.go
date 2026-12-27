package producthttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/shared/imagevariant"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type stubResellerDisplayPricer struct {
	result *reseller.DisplayPriceResult
	err    error
}

func (s stubResellerDisplayPricer) LoadDisplayPricingBatch(tenant reseller.TenantContext, products []productdomain.Product) (*reseller.DisplayPricingBatch, error) {
	return &reseller.DisplayPricingBatch{Tenant: tenant}, nil
}

func (s stubResellerDisplayPricer) ResolveDisplayPrices(tenant reseller.TenantContext, product *productdomain.Product, batch *reseller.DisplayPricingBatch) (*reseller.DisplayPriceResult, error) {
	return s.result, s.err
}

func TestDecoratePublicProductDisplayPricePrefersFirstActiveSKU(t *testing.T) {
	h := &PublicHandler{}
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.RequireFromString("59.90")),
		SKUs: []productdomain.ProductSKU{
			{
				ID:          11,
				IsActive:    true,
				SortOrder:   100,
				PriceAmount: money.FromDecimal(decimal.RequireFromString("89.90")),
			},
			{
				ID:          12,
				IsActive:    true,
				SortOrder:   10,
				PriceAmount: money.FromDecimal(decimal.RequireFromString("49.90")),
			},
		},
	}

	item, err := h.decoratePublicProduct(product, nil)
	if err != nil {
		t.Fatalf("decoratePublicProduct failed: %v", err)
	}
	expected := decimal.RequireFromString("89.90")
	if !item.PriceAmount.Decimal.Equal(expected) {
		t.Fatalf("expected display price %s, got: %s", expected.String(), item.PriceAmount.String())
	}
}

func TestDecoratePublicProductForTenantUsesResellerPricesAndHidesMainDiscounts(t *testing.T) {
	product := &productdomain.Product{
		ID:          1,
		Slug:        "reseller-display",
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		WholesalePrices: productdomain.WholesalePriceTiers{
			{MinQuantity: 5, UnitPrice: money.FromDecimal(decimal.NewFromInt(80))},
		},
		SKUs: []productdomain.ProductSKU{
			{
				ID:          11,
				ProductID:   1,
				SKUCode:     "VISIBLE",
				IsActive:    true,
				SortOrder:   100,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
			},
			{
				ID:          12,
				ProductID:   1,
				SKUCode:     "HIDDEN",
				IsActive:    true,
				SortOrder:   10,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(90)),
			},
		},
	}
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{
		Visible:      true,
		ProductID:    1,
		DisplaySKUID: 11,
		DisplayPrice: money.FromDecimal(decimal.NewFromInt(130)),
		SKUPrices: map[uint]money.Amount{
			11: money.FromDecimal(decimal.NewFromInt(130)),
		},
		HiddenSKUIDs: map[uint]bool{12: true},
	}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")

	item, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if err != nil {
		t.Fatalf("decoratePublicProductForTenant failed: %v", err)
	}
	if !item.PriceAmount.Decimal.Equal(decimal.NewFromInt(130)) {
		t.Fatalf("expected reseller product price 130, got %s", item.PriceAmount.String())
	}
	if len(item.SKUs) != 1 || item.SKUs[0].ID != 11 {
		t.Fatalf("expected only visible sku 11, got %+v", item.SKUs)
	}
	if !item.SKUs[0].PriceAmount.Decimal.Equal(decimal.NewFromInt(130)) {
		t.Fatalf("expected reseller sku price 130, got %s", item.SKUs[0].PriceAmount.String())
	}
	if item.PromotionPriceAmount != nil || item.PromotionID != nil || len(item.PromotionRules) > 0 {
		t.Fatalf("reseller display must not expose main promotion fields: %+v", item)
	}
	if len(item.WholesalePrices) > 0 {
		t.Fatalf("reseller display must not expose main wholesale prices: %+v", item.WholesalePrices)
	}
}

func TestDecoratePublicProductForTenantHiddenProduct(t *testing.T) {
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{Visible: false}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		SKUs: []productdomain.ProductSKU{
			{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
		},
	}

	_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
		t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
	}
}

func TestDecoratePublicProductForTenantAllHiddenSKUsReturnsNotListed(t *testing.T) {
	h := &PublicHandler{pricer: stubResellerDisplayPricer{result: &reseller.DisplayPriceResult{
		Visible:      true,
		DisplayPrice: money.FromDecimal(decimal.NewFromInt(100)),
		HiddenSKUIDs: map[uint]bool{11: true, 12: true},
	}}}
	tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
	product := &productdomain.Product{
		ID:          1,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		SKUs: []productdomain.ProductSKU{
			{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
			{ID: 12, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(120))},
		},
	}

	_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
	if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
		t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
	}
}

func TestDecoratePublicProductForTenantInvalidDisplayPricingIsHidden(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "below base", err: reseller.ErrPriceBelowBase},
		{name: "markup exceeds max", err: reseller.ErrMarkupExceeded},
		{name: "unknown pricing mode", err: reseller.ErrPricingModeInvalid},
		{name: "already not listed", err: productcontract.ErrResellerProductNotListed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &PublicHandler{pricer: stubResellerDisplayPricer{err: tt.err}}
			tenant := reseller.ResellerTenantContext("shop.example.test", 10, 99, "shop.example.test")
			product := &productdomain.Product{
				ID:          1,
				PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
				SKUs: []productdomain.ProductSKU{
					{ID: 11, ProductID: 1, IsActive: true, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
				},
			}
			_, err := h.decoratePublicProductForTenant(product, nil, tenant, &reseller.DisplayPricingBatch{})
			if !errors.Is(err, productcontract.ErrResellerProductNotListed) {
				t.Fatalf("expected ErrResellerProductNotListed, got %v", err)
			}
		})
	}
}

type recordingPublicQueries struct {
	query productcontract.PublicListQuery
}

func (r *recordingPublicQueries) ListPublicForTenantWithQuery(_ reseller.TenantContext, query productcontract.PublicListQuery) ([]productdomain.Product, int64, error) {
	r.query = query
	return nil, 0, nil
}

func (r *recordingPublicQueries) GetPublicBySlugForTenant(reseller.TenantContext, string) (*productdomain.Product, error) {
	return nil, productcontract.ErrNotFound
}

func (*recordingPublicQueries) ApplyAutoStockCounts([]productdomain.Product) error {
	return nil
}

func serveProducts(t *testing.T, target string) (*recordingPublicQueries, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	queries := &recordingPublicQueries{}
	handler := NewPublicHandler(queries, nil, nil, nil, nil, nil, &relatedPostReaderStub{}, nil)
	router := gin.New()
	RegisterPublicRoutes(router, handler)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return queries, recorder
}

func TestGetProductsParsesSortPriceAndTag(t *testing.T) {
	queries, recorder := serveProducts(t, "/products?category_id=3&search=%20keyword%20&sort=price_asc&price_min=10.5&price_max=99&tag=hot&page=2&page_size=8")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	got := queries.query
	if got.CategoryID != "3" || got.Search != "keyword" || got.Sort != "price_asc" || got.Tag != "hot" {
		t.Fatalf("unexpected query fields: %#v", got)
	}
	if got.Page != 2 || got.PageSize != 8 {
		t.Fatalf("unexpected pagination: page=%d page_size=%d", got.Page, got.PageSize)
	}
	if got.PriceMin == nil || got.PriceMin.String() != "10.5" {
		t.Fatalf("unexpected price_min: %v", got.PriceMin)
	}
	if got.PriceMax == nil || got.PriceMax.String() != "99" {
		t.Fatalf("unexpected price_max: %v", got.PriceMax)
	}
}

func TestGetProductsIgnoresMalformedPriceBounds(t *testing.T) {
	queries, recorder := serveProducts(t, "/products?price_min=1%20OR%201%3D1&price_max=-5")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if queries.query.PriceMin != nil {
		t.Fatalf("malformed price_min must be dropped, got %v", queries.query.PriceMin)
	}
	if queries.query.PriceMax != nil {
		t.Fatalf("negative price_max must be dropped, got %v", queries.query.PriceMax)
	}
}

func TestGetProductsPassesInjectionAttemptsThroughAsPlainValues(t *testing.T) {
	queries, recorder := serveProducts(t, "/products?sort=price%3BDROP%20TABLE%20products&tag=%27%20OR%201%3D1--")
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", recorder.Code, recorder.Body.String())
	}
	// transport 不做语义判断：非法 sort 原样下传由 store 白名单回退，tag 只作为普通值绑定。
	if queries.query.Sort != "price;DROP TABLE products" {
		t.Fatalf("sort must be forwarded verbatim for store whitelist, got %q", queries.query.Sort)
	}
	if queries.query.Tag != "' OR 1=1--" {
		t.Fatalf("tag must be forwarded verbatim as a bound value, got %q", queries.query.Tag)
	}
}

type staticImageProductQueries struct {
	product productdomain.Product
}

func (s staticImageProductQueries) ListPublicForTenantWithQuery(reseller.TenantContext, productcontract.PublicListQuery) ([]productdomain.Product, int64, error) {
	return []productdomain.Product{s.product}, 1, nil
}

func (s staticImageProductQueries) GetPublicBySlugForTenant(reseller.TenantContext, string) (*productdomain.Product, error) {
	product := s.product
	return &product, nil
}

func (staticImageProductQueries) ApplyAutoStockCounts([]productdomain.Product) error { return nil }

type imageVariantProviderStub struct {
	table map[string][]imagevariant.VariantRef
	calls int
}

func (s *imageVariantProviderStub) ImageVariants(images []string) map[string][]imagevariant.VariantRef {
	s.calls++
	result := map[string][]imagevariant.VariantRef{}
	for _, image := range images {
		if refs, ok := s.table[image]; ok {
			result[image] = refs
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func requestPublicProductWithImageVariants(t *testing.T, path string, provider ImageVariantProvider) map[string]any {
	t.Helper()
	gin.SetMode(gin.TestMode)
	product := productdomain.Product{
		ID:        1,
		Slug:      "demo",
		TitleJSON: map[string]any{"zh-CN": "演示"},
		Images:    jsonslice.Strings{"/uploads/product/2026/12/demo.png"},
	}
	handler := NewPublicHandler(staticImageProductQueries{product: product}, nil, nil, nil, nil, nil, &relatedPostReaderStub{}, provider)
	router := gin.New()
	RegisterPublicRoutes(router, handler)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", path, recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body
}

func extractPublicImageVariants(t *testing.T, body map[string]any, list bool) any {
	t.Helper()
	data, ok := body["data"]
	if !ok {
		t.Fatalf("response has no data: %#v", body)
	}
	if list {
		items, ok := data.([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("unexpected list data: %#v", data)
		}
		item, _ := items[0].(map[string]any)
		return item["image_variants"]
	}
	item, _ := data.(map[string]any)
	return item["image_variants"]
}

// TestPublicProductExposesExplicitImageVariants 公开商品列表/详情响应带 image_variants：
// 以原图 URL 为键，列出 {width, url, format}（含 png/webp 格式标记），不动 images。
func TestPublicProductExposesExplicitImageVariants(t *testing.T) {
	const imageURL = "/uploads/product/2026/12/demo.png"
	provider := &imageVariantProviderStub{table: map[string][]imagevariant.VariantRef{
		imageURL: {
			{Width: 64, URL: "/uploads/product/2026/12/demo-64.webp", Format: imagevariant.FormatWEBP},
			{Width: 480, URL: "/uploads/product/2026/12/demo-480.webp", Format: imagevariant.FormatWEBP},
			{Width: 240, URL: "/uploads/product/2026/12/demo-240.png", Format: imagevariant.FormatPNG},
		},
	}}

	for _, tc := range []struct {
		path string
		list bool
	}{
		{path: "/products", list: true},
		{path: "/products/demo", list: false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			body := requestPublicProductWithImageVariants(t, tc.path, provider)
			raw := extractPublicImageVariants(t, body, tc.list)
			table, ok := raw.(map[string]any)
			if !ok {
				t.Fatalf("image_variants = %#v, want map", raw)
			}
			entries, ok := table[imageURL].([]any)
			if !ok || len(entries) != 3 {
				t.Fatalf("image_variants[%s] = %#v, want 3 entries", imageURL, table[imageURL])
			}
			first, _ := entries[0].(map[string]any)
			if first["width"] != float64(64) || first["url"] != "/uploads/product/2026/12/demo-64.webp" || first["format"] != "webp" {
				t.Errorf("first variant = %#v", first)
			}
			third, _ := entries[2].(map[string]any)
			if third["format"] != "png" {
				t.Errorf("png variant format = %#v, want png", third["format"])
			}
			// images 字段保持原样（不改成对象/不改写后缀）。
			var data map[string]any
			if tc.list {
				data = body["data"].([]any)[0].(map[string]any)
			} else {
				data = body["data"].(map[string]any)
			}
			images, _ := data["images"].([]any)
			if len(images) != 1 || images[0] != imageURL {
				t.Errorf("images = %#v, want [%q]", data["images"], imageURL)
			}
		})
	}
	if provider.calls != 2 {
		t.Errorf("provider calls = %d, want 2", provider.calls)
	}
}

// TestPublicProductOmitsImageVariantsWithoutProvider provider 为 nil（或没有可用档位）时
// 不输出 image_variants 字段，老客户端/老前端回落旧行为。
func TestPublicProductOmitsImageVariantsWithoutProvider(t *testing.T) {
	body := requestPublicProductWithImageVariants(t, "/products/demo", nil)
	if raw := extractPublicImageVariants(t, body, false); raw != nil {
		t.Fatalf("image_variants = %#v, want absent (nil) when provider is nil", raw)
	}
}
