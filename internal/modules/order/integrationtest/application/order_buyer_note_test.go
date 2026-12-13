package application_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	. "github.com/dujiao-next/internal/modules/order/application"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type buyerNoteQueue struct{ enqueued int }

func (q *buyerNoteQueue) Enabled() bool { return true }
func (q *buyerNoteQueue) EnqueueTimeoutCancel(_ uint, _ time.Duration) error {
	q.enqueued++
	return nil
}
func (q *buyerNoteQueue) EnqueueStatusEmail(_ uint, _ string) error { return nil }

type buyerNoteFixture struct {
	db      *gorm.DB
	svc     *OrderService
	queue   *buyerNoteQueue
	user    userdomain.User
	product productdomain.Product
	sku     productdomain.ProductSKU
}

func newBuyerNoteFixture(t *testing.T) buyerNoteFixture {
	t.Helper()
	dsn := fmt.Sprintf("file:order_buyer_note_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db failed: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&userdomain.User{},
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&fulfillmentdomain.Fulfillment{},
		&promotiondomain.Promotion{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	buyer := userdomain.User{Email: "buyer-note@example.com", PasswordHash: "hash"}
	if err := db.Create(&buyer).Error; err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	category := categorydomain.Category{Slug: "buyer-note", NameJSON: jsonmap.JSON{"zh-CN": "buyer-note"}, IsActive: true}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}
	product := productdomain.Product{
		CategoryID:      category.ID,
		Slug:            "buyer-note-product",
		TitleJSON:       jsonmap.JSON{"zh-CN": "buyer-note-product"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
		PurchaseType:    constants.ProductPurchaseGuest,
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	sku := productdomain.ProductSKU{
		ProductID:        product.ID,
		SKUCode:          productdomain.DefaultSKUCode,
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(10)),
		ManualStockTotal: constants.ManualStockUnlimited,
		IsActive:         true,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku failed: %v", err)
	}

	queue := &buyerNoteQueue{}
	svc := NewOrderService(OrderServiceOptions{
		OrderStore:      ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes"),
		UserStore:       userstore.New(db),
		ProductStore:    productgormstore.NewProductStore(db),
		ProductSKUStore: productgormstore.NewSKUStore(db),
		Queue:           queue,
		PromotionRepo:   promotiongormstore.New(db),
		ExpireMinutes:   15,
	})
	return buyerNoteFixture{db: db, svc: svc, queue: queue, user: buyer, product: product, sku: sku}
}

// assertBuyerNoteStored 校验主订单与子订单的落库值（含 <script> 必须原样存储）。
func assertBuyerNoteStored(t *testing.T, f buyerNoteFixture, order *orderdomain.Order, want string) {
	t.Helper()
	if order.BuyerNote != want {
		t.Fatalf("in-memory order buyer_note = %q, want %q", order.BuyerNote, want)
	}
	var row orderdomain.Order
	if err := f.db.First(&row, order.ID).Error; err != nil {
		t.Fatalf("reload order: %v", err)
	}
	if row.BuyerNote != want {
		t.Fatalf("persisted parent buyer_note = %q, want %q", row.BuyerNote, want)
	}
	if want == "" && strings.Contains(strings.ToLower(row.BuyerNote), "<script") {
		t.Fatalf("buyer note must be stored as plain text, got %q", row.BuyerNote)
	}
	if len(order.Children) > 0 {
		var childRow orderdomain.Order
		if err := f.db.Where("parent_id = ?", order.ID).First(&childRow).Error; err != nil {
			t.Fatalf("reload child order: %v", err)
		}
		if childRow.BuyerNote != want {
			t.Fatalf("child buyer_note = %q, want %q", childRow.BuyerNote, want)
		}
	}
}

func TestCreateOrderBuyerNoteStoredVerbatim(t *testing.T) {
	f := newBuyerNoteFixture(t)
	note := `请发货到 <script>alert("xss")</script>，备注: "引号" & '单引号' <b>加粗</b>`
	order, err := f.svc.CreateOrder(CreateOrderInput{
		UserID:    f.user.ID,
		Items:     []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote: note,
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	assertBuyerNoteStored(t, f, order, note)
}

func TestCreateGuestOrderBuyerNoteStoredVerbatim(t *testing.T) {
	f := newBuyerNoteFixture(t)
	note := "游客留言：<&>\"'` 混合字符"
	order, err := f.svc.CreateGuestOrder(CreateGuestOrderInput{
		Email:         "guest-buyer-note@example.com",
		OrderPassword: "guest-pass",
		Items:         []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote:     note,
	})
	if err != nil {
		t.Fatalf("CreateGuestOrder failed: %v", err)
	}
	assertBuyerNoteStored(t, f, order, note)
}

func TestCreateOrderBuyerNoteEmptyIsAllowed(t *testing.T) {
	f := newBuyerNoteFixture(t)
	order, err := f.svc.CreateOrder(CreateOrderInput{
		UserID: f.user.ID,
		Items:  []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	assertBuyerNoteStored(t, f, order, "")

	guest, err := f.svc.CreateGuestOrder(CreateGuestOrderInput{
		Email:         "guest-empty-note@example.com",
		OrderPassword: "guest-pass",
		Items:         []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote:     "   ",
	})
	if err != nil {
		t.Fatalf("CreateGuestOrder failed: %v", err)
	}
	assertBuyerNoteStored(t, f, guest, "")
}

func TestCreateOrderBuyerNoteAtLimitAccepted(t *testing.T) {
	f := newBuyerNoteFixture(t)
	note := strings.Repeat("买", orderdomain.BuyerNoteMaxLength)
	if len([]rune(note)) != orderdomain.BuyerNoteMaxLength {
		t.Fatalf("test setup: note length %d", len([]rune(note)))
	}
	order, err := f.svc.CreateOrder(CreateOrderInput{
		UserID:    f.user.ID,
		Items:     []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote: note,
	})
	if err != nil {
		t.Fatalf("CreateOrder at limit should succeed: %v", err)
	}
	assertBuyerNoteStored(t, f, order, note)
}

func TestCreateOrderBuyerNoteTooLongRejected(t *testing.T) {
	f := newBuyerNoteFixture(t)
	note := strings.Repeat("买", orderdomain.BuyerNoteMaxLength+1)
	_, err := f.svc.CreateOrder(CreateOrderInput{
		UserID:    f.user.ID,
		Items:     []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote: note,
	})
	if !errors.Is(err, ErrBuyerNoteTooLong) {
		t.Fatalf("expected ErrBuyerNoteTooLong, got %v", err)
	}

	_, err = f.svc.CreateGuestOrder(CreateGuestOrderInput{
		Email:         "guest-toolong@example.com",
		OrderPassword: "guest-pass",
		Items:         []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote:     note,
	})
	if !errors.Is(err, ErrBuyerNoteTooLong) {
		t.Fatalf("guest expected ErrBuyerNoteTooLong, got %v", err)
	}

	// 预览路径同样拒绝，保证 preview 与 create 口径一致
	_, err = f.svc.PreviewOrder(CreateOrderInput{
		UserID:    f.user.ID,
		Items:     []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote: note,
	})
	if !errors.Is(err, ErrBuyerNoteTooLong) {
		t.Fatalf("preview expected ErrBuyerNoteTooLong, got %v", err)
	}
}

func TestCreateOrderBuyerNoteTooLongDoesNotPersistOrder(t *testing.T) {
	f := newBuyerNoteFixture(t)
	note := strings.Repeat("买", orderdomain.BuyerNoteMaxLength+1)
	_, err := f.svc.CreateOrder(CreateOrderInput{
		UserID:    f.user.ID,
		Items:     []CreateOrderItem{{ProductID: f.product.ID, SKUID: f.sku.ID, Quantity: 1}},
		BuyerNote: note,
	})
	if !errors.Is(err, ErrBuyerNoteTooLong) {
		t.Fatalf("expected ErrBuyerNoteTooLong, got %v", err)
	}
	var count int64
	if err := f.db.Model(&orderdomain.Order{}).Count(&count).Error; err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if count != 0 {
		t.Fatalf("rejected order must not persist rows, got %d", count)
	}
}
