package presenter

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

func newMoney(value string) money.Amount {
	return money.FromDecimal(decimal.RequireFromString(value))
}

func TestOrderDetailOmitsSensitiveFields(t *testing.T) {
	now := time.Now()
	couponID := uint(10)
	promotionID := uint(20)
	affiliateID := uint(30)
	memberLevelID := uint(5)

	order := &orderdomain.Order{
		ID:                 1,
		OrderNo:            "ORD-001",
		UserID:             99,
		GuestEmail:         "guest@test.com",
		GuestPassword:      "secret123",
		Status:             "paid",
		Currency:           "CNY",
		TotalAmount:        newMoney("100.00"),
		ClientIP:           "192.168.1.1",
		AffiliateProfileID: &affiliateID,
		AffiliateCode:      "AFF-SECRET",
		CouponID:           &couponID,
		PromotionID:        &promotionID,
		MemberLevelID:      &memberLevelID,
		CreatedAt:          now,
		UpdatedAt:          now,
		Items: []orderdomain.OrderItem{
			{
				ID:                 1,
				OrderID:            1,
				ProductID:          5,
				SKUID:              10,
				TitleJSON:          jsonmap.JSON{"zh-CN": "商品A"},
				CostPrice:          newMoney("50.00"),
				OriginalUnitPrice:  newMoney("120.00"),
				UnitPrice:          newMoney("100.00"),
				OriginalTotalPrice: newMoney("120.00"),
				TotalPrice:         newMoney("100.00"),
				Quantity:           1,
				FulfillmentType:    "upstream",
			},
		},
		Fulfillment: &fulfillmentdomain.Fulfillment{
			ID:     1,
			Type:   "upstream",
			Status: "delivered",
		},
	}

	detail := NewOrderDetail(order)
	data, err := json.Marshal(detail)
	if err != nil {
		t.Fatal(err)
	}
	jsonStr := string(data)

	// 敏感字段不应出现
	sensitiveFields := []string{
		"client_ip", "affiliate_profile_id", "affiliate_code",
		"coupon_id", "promotion_id", "member_level_id",
		"user_id", "guest_password", "updated_at",
		"cost_price", "order_id", "product_id", "sku_id",
		"delivered_by", "parent_id",
	}
	for _, field := range sensitiveFields {
		if strings.Contains(jsonStr, `"`+field+`"`) {
			t.Errorf("sensitive field %q should not appear in JSON", field)
		}
	}

	// 公开字段应存在
	publicFields := []string{
		"order_no", "total_amount", "status", "currency",
		"guest_email", "original_unit_price", "unit_price",
		"original_total_price", "fulfillment_type",
	}
	for _, field := range publicFields {
		if !strings.Contains(jsonStr, `"`+field+`"`) {
			t.Errorf("public field %q should appear in JSON", field)
		}
	}

	// upstream 应被伪装为 manual
	if strings.Contains(jsonStr, `"upstream"`) {
		t.Error("upstream fulfillment type should be masked as manual")
	}
	if !strings.Contains(jsonStr, `"manual"`) {
		t.Error("fulfillment type should be manual after masking")
	}
}

func TestOrderDetailHidesInstructionsBeforePayment(t *testing.T) {
	instructions := jsonmap.JSON{"zh-CN": "账号使用方法：…"}
	mkOrder := func(paidAt *time.Time) *orderdomain.Order {
		return &orderdomain.Order{
			ID:          42,
			OrderNo:     "ORD-INST",
			Status:      "pending_payment",
			Currency:    "CNY",
			TotalAmount: newMoney("9.90"),
			PaidAt:      paidAt,
			Items: []orderdomain.OrderItem{
				{
					ID:               1,
					ProductID:        5,
					SKUID:            10,
					TitleJSON:        jsonmap.JSON{"zh-CN": "商品A"},
					InstructionsJSON: instructions,
					FulfillmentType:  "auto",
				},
			},
		}
	}

	// 未付款：instructions 必须被屏蔽
	unpaid := NewOrderDetail(mkOrder(nil))
	if unpaid.Items[0].Instructions != nil {
		t.Fatalf("unpaid order must not expose instructions, got %v", unpaid.Items[0].Instructions)
	}

	// 已付款：instructions 正常返回
	now := time.Now()
	paid := NewOrderDetail(mkOrder(&now))
	if paid.Items[0].Instructions == nil {
		t.Fatal("paid order should expose instructions")
	}
	if got := paid.Items[0].Instructions["zh-CN"]; got != "账号使用方法：…" {
		t.Fatalf("instructions mismatch: %v", got)
	}

	// Summary 路径永远不应包含 instructions
	summary := NewOrderSummary(mkOrder(&now))
	if summary.Items[0].Instructions != nil {
		t.Fatal("order summary must never expose instructions")
	}
}

func TestOrderSummaryOmitsSensitiveFields(t *testing.T) {
	order := &orderdomain.Order{
		ID:                      1,
		OrderNo:                 "ORD-002",
		UserID:                  99,
		ClientIP:                "10.0.0.1",
		AffiliateCode:           "AFF-X",
		Status:                  "pending",
		Currency:                "USD",
		DiscountAmount:          newMoney("5.00"),
		MemberDiscountAmount:    newMoney("2.00"),
		PromotionDiscountAmount: newMoney("3.00"),
		TotalAmount:             newMoney("50.00"),
		CreatedAt:               time.Now(),
	}

	summary := NewOrderSummary(order)
	data, _ := json.Marshal(summary)
	jsonStr := string(data)

	if strings.Contains(jsonStr, `"client_ip"`) {
		t.Error("client_ip should not appear in summary")
	}
	if strings.Contains(jsonStr, `"user_id"`) {
		t.Error("user_id should not appear in summary")
	}
	if summary.OrderNo != "ORD-002" {
		t.Errorf("expected order_no=ORD-002, got %s", summary.OrderNo)
	}
	if summary.DiscountAmount.String() != "5.00" {
		t.Errorf("expected discount_amount=5.00, got %s", summary.DiscountAmount.String())
	}
	if summary.MemberDiscountAmount.String() != "2.00" {
		t.Errorf("expected member_discount_amount=2.00, got %s", summary.MemberDiscountAmount.String())
	}
	if summary.PromotionDiscountAmount.String() != "3.00" {
		t.Errorf("expected promotion_discount_amount=3.00, got %s", summary.PromotionDiscountAmount.String())
	}
}

func TestNewOrderDetailTruncated(t *testing.T) {
	lines := make([]string, 200)
	for i := range lines {
		lines[i] = "line"
	}
	order := &orderdomain.Order{
		ID:      1,
		OrderNo: "ORD-003",
		Status:  "delivered",
		Fulfillment: &fulfillmentdomain.Fulfillment{
			ID:      1,
			Type:    "auto",
			Status:  "delivered",
			Payload: strings.Join(lines, "\n"),
		},
	}

	detail := NewOrderDetailTruncated(order)
	if detail.Fulfillment == nil {
		t.Fatal("expected fulfillment")
	}
	if detail.Fulfillment.PayloadLineCount != 200 {
		t.Errorf("expected 200 lines, got %d", detail.Fulfillment.PayloadLineCount)
	}
	resultLines := strings.Split(detail.Fulfillment.Payload, "\n")
	if len(resultLines) != fulfillmentdomain.PayloadMaxPreviewLines {
		t.Errorf("expected truncated to %d lines, got %d", fulfillmentdomain.PayloadMaxPreviewLines, len(resultLines))
	}
}

func TestNewOrderDetailNilSafety(t *testing.T) {
	order := &orderdomain.Order{
		ID:      1,
		OrderNo: "ORD-NIL",
		Status:  "pending",
	}
	detail := NewOrderDetail(order)
	if detail.Fulfillment != nil {
		t.Error("expected nil fulfillment")
	}
	if detail.Items != nil {
		t.Error("expected nil items")
	}
}

func TestResolveOnlineDueAmount(t *testing.T) {
	total := money.FromDecimal(decimal.RequireFromString("10.00"))
	wallet := money.FromDecimal(decimal.RequireFromString("3.00"))
	amount := func(v string) money.Amount { return money.FromDecimal(decimal.RequireFromString(v)) }

	t.Run("pending payment amount wins and keeps fee", func(t *testing.T) {
		got := ResolveOnlineDueAmount(constants.OrderStatusPendingPayment, total, wallet,
			&paymentdomain.Payment{Amount: amount("7.06"), Status: constants.PaymentStatusPending}, true)
		if got == nil {
			t.Fatal("pending_payment 必须返回非 nil（适用）")
		}
		if got.StringFixed(2) != "7.06" {
			t.Fatalf("want 7.06 (incl. fee), got %s", got.StringFixed(2))
		}
	})

	t.Run("falls back to total minus wallet", func(t *testing.T) {
		got := ResolveOnlineDueAmount(constants.OrderStatusPendingPayment, total, wallet, nil, false)
		if got == nil || got.StringFixed(2) != "7.00" {
			t.Fatalf("want 7.00, got %v", got)
		}
	})

	t.Run("zero amount stays non-nil when wallet covers all", func(t *testing.T) {
		full := money.FromDecimal(decimal.RequireFromString("10.00"))
		got := ResolveOnlineDueAmount(constants.OrderStatusPendingPayment, full, full, nil, false)
		if got == nil {
			t.Fatal("待付 0 必须是 &0（适用），不能是 nil（不适用）")
		}
		if !got.IsZero() {
			t.Fatalf("want 0.00, got %s", got.StringFixed(2))
		}
	})

	t.Run("nil when not pending payment", func(t *testing.T) {
		for _, status := range []string{constants.OrderStatusPaid, constants.OrderStatusCanceled, constants.OrderStatusRefunded} {
			if got := ResolveOnlineDueAmount(status, total, wallet, &paymentdomain.Payment{Amount: amount("10.00")}, false); got != nil {
				t.Fatalf("status %s should return nil, got %s", status, got.StringFixed(2))
			}
		}
	})
}

// 序列化契约：null（不适用）/ "0.00"（待付 0）/ "5.00"（有待付）三种形态都必须能表达。
// money.Amount 的 MarshalJSON 是值接收者，所以「不适用」只能靠指针 nil 表达。
func TestOrderDetailOnlineDueAmountJSONShapes(t *testing.T) {
	cases := []struct {
		name string
		due  *money.Amount
		want string
	}{
		{name: "not_applicable", due: nil, want: `"online_due_amount":null`},
		{name: "zero_due", due: ptrAmount("0.00"), want: `"online_due_amount":"0.00"`},
		{name: "positive_due", due: ptrAmount("5.00"), want: `"online_due_amount":"5.00"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(OrderDetail{OnlineDueAmount: tc.due})
			if err != nil {
				t.Fatalf("marshal failed: %v", err)
			}
			if !strings.Contains(string(raw), tc.want) {
				t.Fatalf("want %s in %s", tc.want, raw)
			}
		})
	}
}

func ptrAmount(v string) *money.Amount {
	a := money.FromDecimal(decimal.RequireFromString(v))
	return &a
}
