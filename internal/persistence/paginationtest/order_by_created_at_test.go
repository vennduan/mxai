// Package paginationtest 校验「按时间/金额排序 + 分页」的查询在排序键取值完全相同时
// 仍以 id 作为 tiebreaker，逐页遍历不重复、不遗漏。
//
// 这些查询分散在 11 个 gormstore 实现中，跨模块用例统一放在这个中立包里，
// 以免在任一模块内部引入对其他模块 infrastructure 的依赖。将来新增同类查询时，
// 在下面的 cases 表里加一行即可（seed 需返回 12 条排序键完全相同的记录）。
package paginationtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	apicredentialcontract "github.com/dujiao-next/internal/modules/apicredential/contract"
	apicredentialdomain "github.com/dujiao-next/internal/modules/apicredential/domain"
	apicredentialstore "github.com/dujiao-next/internal/modules/apicredential/infrastructure/gormstore"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	mappingstore "github.com/dujiao-next/internal/modules/catalog/mapping/infrastructure/gormstore"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	contentstore "github.com/dujiao-next/internal/modules/content/infrastructure/gormstore"
	downstreamcontract "github.com/dujiao-next/internal/modules/downstreamcallback/contract"
	downstreamdomain "github.com/dujiao-next/internal/modules/downstreamcallback/domain"
	downstreamstore "github.com/dujiao-next/internal/modules/downstreamcallback/infrastructure/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	externalidentitycontract "github.com/dujiao-next/internal/modules/identity/externalidentity/contract"
	externalidentitydomain "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	externalidentitystore "github.com/dujiao-next/internal/modules/identity/externalidentity/infrastructure/gormstore"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	procurementcontract "github.com/dujiao-next/internal/modules/procurement/contract"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	procurementstore "github.com/dujiao-next/internal/modules/procurement/infrastructure/gormstore"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	resellerstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"
	siteconnectioncontract "github.com/dujiao-next/internal/modules/siteconnection/contract"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	siteconnectionstore "github.com/dujiao-next/internal/modules/siteconnection/infrastructure/gormstore"
	broadcastcontract "github.com/dujiao-next/internal/modules/telegram/broadcast/contract"
	broadcastdomain "github.com/dujiao-next/internal/modules/telegram/broadcast/domain"
	broadcaststore "github.com/dujiao-next/internal/modules/telegram/broadcast/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	// identicalRowCount 是每张表写入的排序键完全相同的记录数。
	identicalRowCount = 12
	// pageSize 让 12 条记录被切成 3 页，保证存在跨页边界而不是单页返回。
	pageSize = 5
	// repeats 重复跑完整遍历，用于捕获「通常稳定、偶发翻转」的排序抖动。
	repeats = 10
)

// tiebreakerCase 描述一个待验证的查询。
type tiebreakerCase struct {
	// expected 是 (排序键, id) 全序下的期望 ID 序列。
	expected []uint
	// fetch 返回第 page 页（从 1 开始）的 ID，按查询自身的顺序。
	fetch func(page int) ([]uint, error)
}

func TestCreatedAtPaginationHasStableTiebreaker(t *testing.T) {
	cases := []struct {
		batch string
		name  string
		seed  func(t *testing.T) tiebreakerCase
	}{
		// 第一批：字面 Order("created_at ...") 且同函数内显式 Offset/Limit。
		{batch: "batch1", name: "downstreamcallback.ListPendingCallbacks(created_at ASC, id ASC)", seed: seedDownstreamPending},
		{batch: "batch1", name: "downstreamcallback.ListByCredentialID(created_at DESC, id DESC)", seed: seedDownstreamByCredential},
		{batch: "batch1", name: "catalog.mapping.List(created_at DESC, id DESC)", seed: seedMappingList},
		{batch: "batch1", name: "identity.ListTelegramUsers(created_at DESC, id DESC)", seed: seedTelegramUsers},
		{batch: "batch1", name: "procurement.List(created_at DESC, id DESC)", seed: seedProcurementList},
		{batch: "batch1", name: "siteconnection.List(created_at DESC, id DESC)", seed: seedSiteConnectionList},
		{batch: "batch1", name: "telegram.broadcast.List(created_at DESC, id DESC)", seed: seedBroadcastList},

		// 第二批：分页走 gormutil.ApplyPagination 辅助函数、排序字面量放在变量里、
		// 或排序键带表名前缀，因此第一次按字面 Order("created_at 的 grep 没有命中。
		{batch: "batch2", name: "content.MediaStore.List(created_at DESC, id DESC)", seed: seedMediaList},
		{batch: "batch2", name: "content.PostStore.List(created_at DESC, id DESC)", seed: seedPostListCreated},
		{batch: "batch2", name: "content.PostStore.List(published_at DESC, created_at DESC, id DESC)", seed: seedPostListPublished},
		{batch: "batch2", name: "apicredential.List(created_at DESC, id DESC)", seed: seedApiCredentialList},
		{batch: "batch2", name: "order.ListAdmin(sort=created_at, id DESC)", seed: seedAdminOrderListCreatedAt},
		{batch: "batch2", name: "order.ListAdmin(sort=total_amount, id DESC)", seed: seedAdminOrderListTotalAmount},
		{batch: "batch3", name: "content.BannerStore.List(sort_order DESC, created_at DESC, id DESC)", seed: seedBannerList},
		{batch: "batch3", name: "catalog.product.List(default sort_order DESC, created_at DESC, id DESC)", seed: seedProductListDefault},
		{batch: "batch3", name: "reseller.ListProductsWithSettings(sort_order DESC, created_at DESC, id DESC)", seed: seedResellerProductList},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.batch+"/"+testCase.name, func(t *testing.T) {
			c := testCase.seed(t)

			want := make(map[uint]bool, len(c.expected))
			for _, id := range c.expected {
				want[id] = true
			}
			pages := (len(c.expected) + pageSize - 1) / pageSize

			for attempt := 0; attempt < repeats; attempt++ {
				seen := make(map[uint]int, len(c.expected))
				got := make([]uint, 0, len(c.expected))
				for page := 1; page <= pages; page++ {
					ids, err := c.fetch(page)
					if err != nil {
						t.Fatalf("attempt %d page %d: fetch failed: %v", attempt+1, page, err)
					}
					for _, id := range ids {
						seen[id]++
						got = append(got, id)
					}
				}

				for id, count := range seen {
					if count > 1 {
						t.Fatalf("attempt %d: id %d returned %d times across pages: %v", attempt+1, id, count, got)
					}
				}
				if len(got) != len(c.expected) {
					t.Fatalf("attempt %d: collected %d ids, want %d: %v", attempt+1, len(got), len(c.expected), got)
				}
				for id := range want {
					if seen[id] == 0 {
						t.Fatalf("attempt %d: id %d missing from paginated result: %v", attempt+1, id, got)
					}
				}
				for i := range got {
					if got[i] != c.expected[i] {
						t.Fatalf("attempt %d: page sequence mismatch at %d: got %v, want %v", attempt+1, i, got, c.expected)
					}
				}
			}
		})
	}
}

// openDB 打开一个独立的 in-memory SQLite，并迁移本次用到的表。
func openDB(t *testing.T, models ...interface{}) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:created_at_pagination_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}
	return db
}

func identicalCreatedAt() time.Time {
	return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
}

func seedDownstreamPending(t *testing.T) tiebreakerCase {
	db := openDB(t, &downstreamdomain.OrderRef{})
	store := downstreamstore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		ref := &downstreamdomain.OrderRef{
			OrderID:           uint(i + 1),
			ApiCredentialID:   7,
			DownstreamOrderNo: fmt.Sprintf("remote-%d", i+1),
			CallbackURL:       fmt.Sprintf("https://callback.example.test/%d", i+1),
			CallbackStatus:    downstreamdomain.StatusPending,
		}
		ref.CreatedAt = createdAt
		ref.UpdatedAt = createdAt
		if err := store.Create(ref); err != nil {
			t.Fatalf("create ref: %v", err)
		}
		ids = append(ids, ref.ID)
	}

	return tiebreakerCase{
		expected: ids,
		fetch: func(page int) ([]uint, error) {
			// ListPendingCallbacks 只有 Limit 没有 Offset，「分页不重叠」这条断言对它
			// 不适用（见 PR 正文说明）。这里用「前缀递增取末页」覆盖它的 Order 写法，
			// 其正确性由 created_at, id ASC 的语义保证，不由此断言证明。
			refs, err := store.ListPendingCallbacks(pageSize * page)
			if err != nil {
				return nil, err
			}
			return refIDs(refs)[(page-1)*pageSize:], nil
		},
	}
}

func seedDownstreamByCredential(t *testing.T) tiebreakerCase {
	db := openDB(t, &downstreamdomain.OrderRef{})
	store := downstreamstore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		ref := &downstreamdomain.OrderRef{
			OrderID:           uint(i + 1),
			ApiCredentialID:   9,
			DownstreamOrderNo: fmt.Sprintf("remote-%d", i+1),
			CallbackURL:       fmt.Sprintf("https://callback.example.test/%d", i+1),
			CallbackStatus:    downstreamdomain.StatusPending,
		}
		ref.CreatedAt = createdAt
		ref.UpdatedAt = createdAt
		if err := store.Create(ref); err != nil {
			t.Fatalf("create ref: %v", err)
		}
		ids = append(ids, ref.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			refs, _, err := store.ListByCredentialID(9, downstreamcontract.RefListFilter{
				Page:     page,
				PageSize: pageSize,
			})
			if err != nil {
				return nil, err
			}
			return refIDs(refs), nil
		},
	}
}

func refIDs(refs []downstreamdomain.OrderRef) []uint {
	ids := make([]uint, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ID)
	}
	return ids
}

func seedMappingList(t *testing.T) tiebreakerCase {
	db := openDB(t,
		&siteconnectiondomain.Connection{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&mappingdomain.Mapping{},
	)
	store := mappingstore.NewMappingStore(db)
	connection := seedConnection(t, db, "mapping-conn")
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		product := &productdomain.Product{
			CategoryID:  1,
			Slug:        fmt.Sprintf("mapped-product-%d", i+1),
			TitleJSON:   jsonmap.JSON{"zh-CN": fmt.Sprintf("商品 %d", i+1)},
			PriceAmount: money.FromDecimal(decimal.NewFromInt(10)),
		}
		if err := db.Create(product).Error; err != nil {
			t.Fatalf("create product: %v", err)
		}
		mapping := &mappingdomain.Mapping{
			ConnectionID:      connection.ID,
			LocalProductID:    product.ID,
			UpstreamProductID: uint(1000 + i),
			UpstreamStatus:    mappingdomain.UpstreamStatusActive,
			IsActive:          true,
		}
		mapping.CreatedAt = createdAt
		mapping.UpdatedAt = createdAt
		if err := store.Create(mapping); err != nil {
			t.Fatalf("create mapping: %v", err)
		}
		ids = append(ids, mapping.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			mappings, _, err := store.List(mappingcontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(mappings))
			for _, mapping := range mappings {
				out = append(out, mapping.ID)
			}
			return out, nil
		},
	}
}

func seedTelegramUsers(t *testing.T) tiebreakerCase {
	db := openDB(t, &userdomain.User{}, &externalidentitydomain.Identity{})
	store := externalidentitystore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		user := &userdomain.User{
			Email:        fmt.Sprintf("telegram-%d@example.test", i+1),
			PasswordHash: "hash",
			DisplayName:  fmt.Sprintf("User %d", i+1),
			Status:       "active",
		}
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		identity := &externalidentitydomain.Identity{
			UserID:         user.ID,
			Provider:       "telegram",
			ProviderUserID: fmt.Sprintf("%d", 20000+i),
			Username:       fmt.Sprintf("user_%d", i+1),
		}
		identity.CreatedAt = createdAt
		identity.UpdatedAt = createdAt
		if err := store.Create(identity); err != nil {
			t.Fatalf("create identity: %v", err)
		}
		// 查询返回用户维度投影，用 UserID 作为翻页去重的主键。
		ids = append(ids, user.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			items, _, err := store.ListTelegramUsers(externalidentitycontract.TelegramUserFilter{
				Page:     page,
				PageSize: pageSize,
			})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(items))
			for _, item := range items {
				out = append(out, item.UserID)
			}
			return out, nil
		},
	}
}

func seedProcurementList(t *testing.T) tiebreakerCase {
	db := openDB(t, &siteconnectiondomain.Connection{}, &procurementdomain.Order{})
	store := procurementstore.New(db)
	connection := seedConnection(t, db, "procurement-conn")
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		order := &procurementdomain.Order{
			ConnectionID:    connection.ID,
			LocalOrderNo:    fmt.Sprintf("local-%d", i+1),
			Status:          "pending",
			UpstreamAmount:  money.FromDecimal(decimal.NewFromInt(10)),
			LocalSellAmount: money.FromDecimal(decimal.NewFromInt(12)),
			Currency:        "CNY",
		}
		order.CreatedAt = createdAt
		order.UpdatedAt = createdAt
		if err := store.Create(order); err != nil {
			t.Fatalf("create procurement order: %v", err)
		}
		ids = append(ids, order.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			orders, _, err := store.List(procurementcontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(orders))
			for _, order := range orders {
				out = append(out, order.ID)
			}
			return out, nil
		},
	}
}

func seedSiteConnectionList(t *testing.T) tiebreakerCase {
	db := openDB(t, &siteconnectiondomain.Connection{})
	store := siteconnectionstore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		connection := &siteconnectiondomain.Connection{
			Name:      fmt.Sprintf("conn-%d", i+1),
			BaseURL:   fmt.Sprintf("https://upstream-%d.example.test", i+1),
			ApiKey:    fmt.Sprintf("key-%d", i+1),
			ApiSecret: "secret",
			Protocol:  constants.ConnectionProtocolMxai,
			Status:    "active",
		}
		connection.CreatedAt = createdAt
		connection.UpdatedAt = createdAt
		if err := db.Create(connection).Error; err != nil {
			t.Fatalf("create connection: %v", err)
		}
		ids = append(ids, connection.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			conns, _, err := store.List(siteconnectioncontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(conns))
			for _, conn := range conns {
				out = append(out, conn.ID)
			}
			return out, nil
		},
	}
}

func seedBroadcastList(t *testing.T) tiebreakerCase {
	db := openDB(t, &broadcastdomain.Broadcast{})
	store := broadcaststore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		item := &broadcastdomain.Broadcast{
			Title:         fmt.Sprintf("broadcast-%d", i+1),
			RecipientType: "all",
			Status:        "pending",
			MessageHTML:   "<b>hi</b>",
		}
		item.CreatedAt = createdAt
		item.UpdatedAt = createdAt
		if err := db.Create(item).Error; err != nil {
			t.Fatalf("create broadcast: %v", err)
		}
		ids = append(ids, item.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			items, _, err := store.List(broadcastcontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(items))
			for _, item := range items {
				out = append(out, item.ID)
			}
			return out, nil
		},
	}
}

// ---- 第二批 ----

func seedMediaList(t *testing.T) tiebreakerCase {
	db := openDB(t, &contentdomain.Media{})
	store := contentstore.NewMediaStore(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		item := &contentdomain.Media{
			Name:     fmt.Sprintf("media-%d", i+1),
			Filename: fmt.Sprintf("file-%d.png", i+1),
			Path:     fmt.Sprintf("/uploads/test/file-%d.png", i+1),
			MimeType: "image/png",
			Size:     1024,
			Scene:    "test",
		}
		item.CreatedAt = createdAt
		if err := db.Create(item).Error; err != nil {
			t.Fatalf("create media: %v", err)
		}
		ids = append(ids, item.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			items, _, err := store.List(t.Context(), contentcontract.MediaQuery{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(items))
			for _, item := range items {
				out = append(out, item.ID)
			}
			return out, nil
		},
	}
}

func seedPostListCreated(t *testing.T) tiebreakerCase {
	return seedPostList(t, contentcontract.PostOrderCreatedDesc, false)
}

func seedPostListPublished(t *testing.T) tiebreakerCase {
	// 走 published_at DESC, created_at DESC, id DESC 分支：published_at 全部相同。
	return seedPostList(t, contentcontract.PostOrderPublishedDesc, true)
}

func seedPostList(t *testing.T, order contentcontract.PostOrder, withPublishedAt bool) tiebreakerCase {
	db := openDB(t, &contentdomain.Post{})
	store := contentstore.NewPostStore(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	publishedAt := createdAt.Add(-time.Hour)
	for i := 0; i < identicalRowCount; i++ {
		item := &contentdomain.Post{
			Slug:        fmt.Sprintf("post-%d", i+1),
			Type:        "blog",
			TitleJSON:   jsonmap.JSON{"zh-CN": fmt.Sprintf("文章 %d", i+1)},
			IsPublished: true,
		}
		item.CreatedAt = createdAt
		if withPublishedAt {
			published := publishedAt
			item.PublishedAt = &published
		}
		if err := db.Create(item).Error; err != nil {
			t.Fatalf("create post: %v", err)
		}
		ids = append(ids, item.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			items, _, err := store.List(t.Context(), contentcontract.PostQuery{
				Page:     page,
				PageSize: pageSize,
				Order:    order,
			})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(items))
			for _, item := range items {
				out = append(out, item.ID)
			}
			return out, nil
		},
	}
}

func seedApiCredentialList(t *testing.T) tiebreakerCase {
	db := openDB(t, &userdomain.User{}, &apicredentialdomain.ApiCredential{})
	store := apicredentialstore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		user := &userdomain.User{
			Email:        fmt.Sprintf("api-user-%d@example.test", i+1),
			PasswordHash: "hash",
			DisplayName:  fmt.Sprintf("Api User %d", i+1),
			Status:       "active",
		}
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
		cred := &apicredentialdomain.ApiCredential{
			UserID:   user.ID,
			ApiKey:   fmt.Sprintf("api-key-%d", i+1),
			Status:   "approved",
			IsActive: true,
		}
		cred.CreatedAt = createdAt
		cred.UpdatedAt = createdAt
		if err := store.Create(cred); err != nil {
			t.Fatalf("create credential: %v", err)
		}
		ids = append(ids, cred.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			creds, _, err := store.List(apicredentialcontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(creds))
			for _, cred := range creds {
				out = append(out, cred.ID)
			}
			return out, nil
		},
	}
}

func seedAdminOrderListCreatedAt(t *testing.T) tiebreakerCase {
	return seedAdminOrderList(t, "created_at", "")
}

func seedAdminOrderListTotalAmount(t *testing.T) tiebreakerCase {
	// total_amount 取同一金额，验证动态排序在金额相同时仍以 id 收口。
	return seedAdminOrderList(t, "total_amount", "100")
}

func seedAdminOrderList(t *testing.T, sortBy, amount string) tiebreakerCase {
	db := openDB(t,
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&orderdomain.OrderRefundRecord{},
		&fulfillmentdomain.Fulfillment{},
	)
	store := orderstore.New(db, "test-guest-credential-secret")
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	total := money.FromDecimal(decimal.RequireFromString("0"))
	if amount != "" {
		total = money.FromDecimal(decimal.RequireFromString(amount))
	}
	for i := 0; i < identicalRowCount; i++ {
		order := &orderdomain.Order{
			OrderNo:     fmt.Sprintf("ADMIN-SORT-%02d", i+1),
			UserID:      uint(i + 1),
			Status:      "paid",
			Currency:    "CNY",
			TotalAmount: total,
		}
		order.CreatedAt = createdAt
		order.UpdatedAt = createdAt
		if err := db.Create(order).Error; err != nil {
			t.Fatalf("create order: %v", err)
		}
		ids = append(ids, order.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			orders, _, err := store.ListAdmin(ordercontract.ListFilter{
				Page:      page,
				PageSize:  pageSize,
				SortBy:    sortBy,
				SortOrder: "desc",
			})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(orders))
			for _, order := range orders {
				out = append(out, order.ID)
			}
			return out, nil
		},
	}
}

func reverseUint(ids []uint) []uint {
	out := make([]uint, len(ids))
	for i := range ids {
		out[len(ids)-1-i] = ids[i]
	}
	return out
}

func seedConnection(t *testing.T, db *gorm.DB, name string) *siteconnectiondomain.Connection {
	t.Helper()
	connection := &siteconnectiondomain.Connection{
		Name:      name,
		BaseURL:   fmt.Sprintf("https://%s.example.test", name),
		ApiKey:    name + "-key",
		ApiSecret: "secret",
		Protocol:  constants.ConnectionProtocolMxai,
		Status:    "active",
	}
	if err := db.Create(connection).Error; err != nil {
		t.Fatalf("create connection: %v", err)
	}
	return connection
}

// ---- 第三批：全量核对（`grep -rnE '\.(Order|OrderBy)\('`）后补的 4 处 ----

func seedBannerList(t *testing.T) tiebreakerCase {
	db := openDB(t, &contentdomain.Banner{})
	store := contentstore.NewBannerStore(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		item := &contentdomain.Banner{
			Name:      fmt.Sprintf("banner-%d", i+1),
			Position:  "home",
			TitleJSON: jsonmap.JSON{"zh-CN": fmt.Sprintf("横幅 %d", i+1)},
			Image:     fmt.Sprintf("https://cdn.example.test/banner-%d.png", i+1),
			LinkType:  "none",
			IsActive:  true,
			SortOrder: 0, // sort_order 也全部相同，强制落到 created_at、id
		}
		item.CreatedAt = createdAt
		if err := db.Create(item).Error; err != nil {
			t.Fatalf("create banner: %v", err)
		}
		ids = append(ids, item.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			items, _, err := store.List(t.Context(), contentcontract.BannerQuery{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(items))
			for _, item := range items {
				out = append(out, item.ID)
			}
			return out, nil
		},
	}
}

func seedProductListDefault(t *testing.T) tiebreakerCase {
	db := openDB(t,
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
	)
	store := productstore.NewProductStore(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	// 前台默认排序是 sort_order DESC, created_at DESC, id DESC；
	// 让 sort_order 全部相同，使分页边界只由 created_at + id 决定。
	for i := 0; i < identicalRowCount; i++ {
		product := &productdomain.Product{
			CategoryID:  1,
			Slug:        fmt.Sprintf("default-sort-product-%d", i+1),
			TitleJSON:   jsonmap.JSON{"zh-CN": fmt.Sprintf("商品 %d", i+1)},
			PriceAmount: money.FromDecimal(decimal.NewFromInt(10)),
			IsActive:    true,
			SortOrder:   0,
		}
		product.CreatedAt = createdAt
		if err := db.Create(product).Error; err != nil {
			t.Fatalf("create product: %v", err)
		}
		ids = append(ids, product.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			// 空 Sort 触发 resolvePublicOrderClause 的兜底分支。
			products, _, err := store.List(productcontract.ListFilter{Page: page, PageSize: pageSize})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(products))
			for _, product := range products {
				out = append(out, product.ID)
			}
			return out, nil
		},
	}
}

func seedResellerProductList(t *testing.T) tiebreakerCase {
	db := openDB(t,
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&resellerdomain.ProductSetting{},
	)
	store := resellerstore.New(db)
	ids := make([]uint, 0, identicalRowCount)
	createdAt := identicalCreatedAt()
	for i := 0; i < identicalRowCount; i++ {
		product := &productdomain.Product{
			CategoryID:  1,
			Slug:        fmt.Sprintf("reseller-sort-product-%d", i+1),
			TitleJSON:   jsonmap.JSON{"zh-CN": fmt.Sprintf("商品 %d", i+1)},
			PriceAmount: money.FromDecimal(decimal.NewFromInt(10)),
			IsActive:    true,
			SortOrder:   0,
		}
		product.CreatedAt = createdAt
		if err := db.Create(product).Error; err != nil {
			t.Fatalf("create product: %v", err)
		}
		ids = append(ids, product.ID)
	}

	return tiebreakerCase{
		expected: reverseUint(ids),
		fetch: func(page int) ([]uint, error) {
			rows, _, err := store.ListProductsWithSettings(resellercontract.ProductSettingListFilter{
				Page:       page,
				PageSize:   pageSize,
				ResellerID: 1,
			})
			if err != nil {
				return nil, err
			}
			out := make([]uint, 0, len(rows))
			for _, row := range rows {
				out = append(out, row.Product.ID)
			}
			return out, nil
		},
	}
}

// TestPublishedAtNullOrderingOnSQLite 记录 published_at 可空带来的跨库排序差异。
//
// 注意：这与 created_at 的 tiebreaker 问题是两回事，修法也不同——
//   - created_at 无 tiebreaker：同一库内同值行的相对顺序不确定 → 加 id 有效。
//   - published_at 为 NULL：两库各自确定、但方向相反 → 加 id 无效，必须显式 NULLS LAST。
//
// SQLite 在 DESC 时把 NULL 排在最后；PostgreSQL 默认 NULLS FIRST，DESC 时 NULL 排最前。
// 因此本用例断言的是「当前 SQLite 行为」，不是跨库契约。若将来迁到 PG，
// 迁移检查清单里必须加一条：ORDER BY 显式写 NULLS LAST，或业务上确认「未发布文章置顶」可接受。
func TestPublishedAtNullOrderingOnSQLite(t *testing.T) {
	db := openDB(t, &contentdomain.Post{})
	store := contentstore.NewPostStore(db)
	createdAt := identicalCreatedAt()

	// 两条已发布（published_at 相同），一条未发布（NULL）。
	published := createdAt.Add(-time.Hour)
	first := &contentdomain.Post{
		Slug: "published-1", Type: "blog", TitleJSON: jsonmap.JSON{"zh-CN": "已发布 1"},
		IsPublished: true, PublishedAt: &published,
	}
	first.CreatedAt = createdAt
	second := &contentdomain.Post{
		Slug: "published-2", Type: "blog", TitleJSON: jsonmap.JSON{"zh-CN": "已发布 2"},
		IsPublished: true, PublishedAt: &published,
	}
	second.CreatedAt = createdAt
	unpublished := &contentdomain.Post{
		Slug: "unpublished", Type: "blog", TitleJSON: jsonmap.JSON{"zh-CN": "未发布"},
		IsPublished: false, PublishedAt: nil,
	}
	unpublished.CreatedAt = createdAt
	for _, post := range []*contentdomain.Post{unpublished, first, second} {
		if err := db.Create(post).Error; err != nil {
			t.Fatalf("create post: %v", err)
		}
	}

	items, _, err := store.List(t.Context(), contentcontract.PostQuery{
		Page:     1,
		PageSize: pageSize,
		Order:    contentcontract.PostOrderPublishedDesc,
	})
	if err != nil {
		t.Fatalf("list posts: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 posts, got %d", len(items))
	}
	// SQLite: published_at DESC 把 NULL 排最后，所以未发布的在末位。
	// PostgreSQL: 默认 NULLS FIRST，未发布会跑到最前 —— 这正是需要用 NULLS LAST 显式表达的部分。
	last := items[len(items)-1]
	if last.ID != unpublished.ID {
		t.Fatalf("SQLite 上 published_at DESC 应将 NULL 排最后，实际末位是 %d（未发布为 %d）：%+v",
			last.ID, unpublished.ID, postIDs(items))
	}
	if last.PublishedAt != nil {
		t.Fatalf("expected last row to have NULL published_at, got %v", last.PublishedAt)
	}
}

func postIDs(items []contentdomain.Post) []uint {
	ids := make([]uint, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}
