package presenter

import (
	"strings"
	"time"

	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/constants"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
)

// OrderSummary 订单列表响应（精简字段）
type OrderSummary struct {
	OrderNo                 string          `json:"order_no"`
	Status                  string          `json:"status"`
	Currency                string          `json:"currency"`
	DiscountAmount          money.Amount    `json:"discount_amount"`
	MemberDiscountAmount    money.Amount    `json:"member_discount_amount"`
	PromotionDiscountAmount money.Amount    `json:"promotion_discount_amount"`
	WholesaleDiscountAmount money.Amount    `json:"wholesale_discount_amount"`
	TotalAmount             money.Amount    `json:"total_amount"`
	CreatedAt               time.Time       `json:"created_at"`
	Items                   []OrderItemResp `json:"items,omitempty"`
	Children                []OrderSummary  `json:"children,omitempty"`
}

// NewOrderSummary 从 orderdomain.Order 构造 OrderSummary
func NewOrderSummary(o *orderdomain.Order) OrderSummary {
	s := OrderSummary{
		OrderNo:                 o.OrderNo,
		Status:                  o.Status,
		Currency:                o.Currency,
		DiscountAmount:          o.DiscountAmount,
		MemberDiscountAmount:    o.MemberDiscountAmount,
		PromotionDiscountAmount: o.PromotionDiscountAmount,
		WholesaleDiscountAmount: o.WholesaleDiscountAmount,
		TotalAmount:             o.TotalAmount,
		CreatedAt:               o.CreatedAt,
	}
	for _, item := range o.Items {
		resp := newOrderItemResp(&item)
		resp.Instructions = nil
		s.Items = append(s.Items, resp)
	}
	for i := range o.Children {
		child := NewOrderSummary(&o.Children[i])
		s.Children = append(s.Children, child)
	}
	return s
}

// NewOrderSummaryList 批量转换订单列表
func NewOrderSummaryList(orders []orderdomain.Order) []OrderSummary {
	result := make([]OrderSummary, 0, len(orders))
	for i := range orders {
		result = append(result, NewOrderSummary(&orders[i]))
	}
	return result
}

// OrderDetail 订单详情响应（完整字段）。
// BuyerNote 为买家留言，纯文本：前端展示必须用文本插值（{{ }}），禁止 v-html，
// 它来自任意访客输入，与公告/博客等运营富文本不是同一威胁模型。
type OrderDetail struct {
	OrderNo                  string       `json:"order_no"`
	GuestEmail               string       `json:"guest_email,omitempty"`
	BuyerNote                string       `json:"buyer_note,omitempty"`
	GuestLocale              string       `json:"guest_locale,omitempty"`
	Status                   string       `json:"status"`
	Currency                 string       `json:"currency"`
	OriginalAmount           money.Amount `json:"original_amount"`
	DiscountAmount           money.Amount `json:"discount_amount"`
	MemberDiscountAmount     money.Amount `json:"member_discount_amount"`
	PromotionDiscountAmount  money.Amount `json:"promotion_discount_amount"`
	WholesaleDiscountAmount  money.Amount `json:"wholesale_discount_amount"`
	TotalAmount              money.Amount `json:"total_amount"`
	WalletPaidAmount         money.Amount `json:"wallet_paid_amount"`
	OnlinePaidAmount         money.Amount `json:"online_paid_amount"`
	RefundedAmount           money.Amount `json:"refunded_amount"`
	ExpiresAt                *time.Time   `json:"expires_at"`
	PaidAt                   *time.Time   `json:"paid_at"`
	CanceledAt               *time.Time   `json:"canceled_at"`
	CreatedAt                time.Time    `json:"created_at"`
	AllowedPaymentChannelIDs []uint       `json:"allowed_payment_channel_ids,omitempty"`
	// OnlineDueAmount 是「还差多少在线支付」的展示值，不落库：
	// 有可支付 pending payment 时取该条 Amount（已含手续费），否则取 total_amount - wallet_paid_amount。
	// 用指针：nil = 不适用（非待支付订单，前端不展示待付格子），0 = 适用且钱包已全额抵扣。
	// 两个零值必须可区分，否则「待付 0 元」会被当成「无需支付/不适用」。
	OnlineDueAmount *money.Amount     `json:"online_due_amount"`
	RefundRecords   []OrderRefundResp `json:"refund_records,omitempty"`
	Items           []OrderItemResp   `json:"items,omitempty"`
	Fulfillment     *FulfillmentResp  `json:"fulfillment,omitempty"`
	Children        []OrderDetail     `json:"children,omitempty"`
}

// OrderRefundResp 用户侧订单退款记录响应
type OrderRefundResp struct {
	Type      string       `json:"type"`
	Amount    money.Amount `json:"amount"`
	Currency  string       `json:"currency"`
	Remark    string       `json:"remark,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
}

// NewOrderDetail 从 orderdomain.Order 构造 OrderDetail，
// 内部自动处理 upstream 类型伪装和成本价清除。
func NewOrderDetail(o *orderdomain.Order) OrderDetail {
	d := OrderDetail{
		OrderNo:                 o.OrderNo,
		GuestEmail:              o.GuestEmail,
		BuyerNote:               o.BuyerNote,
		GuestLocale:             o.GuestLocale,
		Status:                  o.Status,
		Currency:                o.Currency,
		OriginalAmount:          o.OriginalAmount,
		DiscountAmount:          o.DiscountAmount,
		MemberDiscountAmount:    o.MemberDiscountAmount,
		PromotionDiscountAmount: o.PromotionDiscountAmount,
		WholesaleDiscountAmount: o.WholesaleDiscountAmount,
		TotalAmount:             o.TotalAmount,
		WalletPaidAmount:        o.WalletPaidAmount,
		OnlinePaidAmount:        o.OnlinePaidAmount,
		RefundedAmount:          o.RefundedAmount,
		ExpiresAt:               o.ExpiresAt,
		PaidAt:                  o.PaidAt,
		CanceledAt:              o.CanceledAt,
		CreatedAt:               o.CreatedAt,
	}
	paid := o.PaidAt != nil
	for _, item := range o.Items {
		resp := newOrderItemResp(&item)
		if !paid {
			resp.Instructions = nil
		}
		d.Items = append(d.Items, resp)
	}
	if o.Fulfillment != nil {
		fr := newFulfillmentResp(o.Fulfillment)
		d.Fulfillment = &fr
	}
	for i := range o.Children {
		d.Children = append(d.Children, NewOrderDetail(&o.Children[i]))
	}
	return d
}

// NewOrderDetailTruncated 同 NewOrderDetail，但额外截断交付内容。
func NewOrderDetailTruncated(o *orderdomain.Order) OrderDetail {
	d := NewOrderDetail(o)
	truncateFulfillment(&d)
	return d
}

func truncateFulfillment(d *OrderDetail) {
	if d.Fulfillment != nil {
		d.Fulfillment.truncatePayload(fulfillmentdomain.PayloadMaxPreviewLines)
	}
	for i := range d.Children {
		truncateFulfillment(&d.Children[i])
	}
}

// OrderItemResp 订单项响应
type OrderItemResp struct {
	Title                    jsonmap.JSON      `json:"title"`
	SKUSnapshot              jsonmap.JSON      `json:"sku_snapshot"`
	Tags                     jsonslice.Strings `json:"tags"`
	Quantity                 int               `json:"quantity"`
	OriginalUnitPrice        money.Amount      `json:"original_unit_price"`
	UnitPrice                money.Amount      `json:"unit_price"`
	OriginalTotalPrice       money.Amount      `json:"original_total_price"`
	TotalPrice               money.Amount      `json:"total_price"`
	CouponDiscountAmount     money.Amount      `json:"coupon_discount_amount"`
	MemberDiscountAmount     money.Amount      `json:"member_discount_amount"`
	PromotionDiscountAmount  money.Amount      `json:"promotion_discount_amount"`
	WholesaleDiscountAmount  money.Amount      `json:"wholesale_discount_amount"`
	FulfillmentType          string            `json:"fulfillment_type"`
	ManualFormSchemaSnapshot jsonmap.JSON      `json:"manual_form_schema_snapshot"`
	ManualFormSubmission     jsonmap.JSON      `json:"manual_form_submission"`
	// Instructions 交付使用说明（多语言 raw JSON，与 Title 字段契约一致，由前端按 locale 解析）。
	// 仅在订单已付款时填充，未付款订单会在 NewOrderDetail 中置 nil；列表场景（NewOrderSummary）永远为 nil。
	// 注意：渠道 API（channel_order.go）为服务端消费者（如 Telegram Bot），那里返回已按 locale 解析的字符串而非 raw JSON。
	Instructions jsonmap.JSON `json:"instructions,omitempty"`
}

func newOrderItemResp(item *orderdomain.OrderItem) OrderItemResp {
	ft := item.FulfillmentType
	if ft == "upstream" {
		ft = "manual"
	}
	return OrderItemResp{
		Title:                    item.TitleJSON,
		SKUSnapshot:              item.SKUSnapshotJSON,
		Tags:                     item.Tags,
		Quantity:                 item.Quantity,
		OriginalUnitPrice:        item.OriginalUnitPrice,
		UnitPrice:                item.UnitPrice,
		OriginalTotalPrice:       item.OriginalTotalPrice,
		TotalPrice:               item.TotalPrice,
		CouponDiscountAmount:     item.CouponDiscount,
		MemberDiscountAmount:     item.MemberDiscount,
		PromotionDiscountAmount:  item.PromotionDiscount,
		WholesaleDiscountAmount:  item.WholesaleDiscount,
		FulfillmentType:          ft,
		ManualFormSchemaSnapshot: item.ManualFormSchemaSnapshotJSON,
		ManualFormSubmission:     item.ManualFormSubmissionJSON,
		Instructions:             item.InstructionsJSON,
	}
	// 注意：CostPrice 不在 DTO 中，白名单模式天然排除
}

// FulfillmentResp 交付记录响应
type FulfillmentResp struct {
	Type             string       `json:"type"`
	Status           string       `json:"status"`
	Payload          string       `json:"payload"`
	PayloadLineCount int          `json:"payload_line_count"`
	DeliveryData     jsonmap.JSON `json:"delivery_data"`
	DeliveredAt      *time.Time   `json:"delivered_at,omitempty"`
}

func newFulfillmentResp(f *fulfillmentdomain.Fulfillment) FulfillmentResp {
	typ := f.Type
	if typ == "upstream" {
		typ = "manual"
	}
	return FulfillmentResp{
		Type:             typ,
		Status:           f.Status,
		Payload:          f.Payload,
		PayloadLineCount: f.PayloadLineCount,
		DeliveryData:     f.LogisticsJSON,
		DeliveredAt:      f.DeliveredAt,
	}
	// 注意：OrderID、DeliveredBy、CreatedAt、UpdatedAt 不在 DTO 中
}

func (fr *FulfillmentResp) truncatePayload(maxLines int) {
	if fr.Payload == "" {
		return
	}
	lines := strings.Split(fr.Payload, "\n")
	fr.PayloadLineCount = len(lines)
	if len(lines) > maxLines {
		fr.Payload = strings.Join(lines[:maxLines], "\n")
	}
}

// ResolveOnlineDueAmount 计算「还差多少在线支付」，只用于展示，不落库。
//
// 返回 *money.Amount：nil 与 0 是两个不同含义，必须在类型上分开——
//   - nil：不适用（非 pending_payment）。presenter 不填 online_due_amount，JSON 里是 null，
//     前端据此不展示「待付」格子；
//   - &0：适用且待付为 0（钱包已全额抵扣）。JSON 里是 "0.00"，前端展示「已用余额全额支付」。
//
// 值类型做不到这点：money.Amount 的 MarshalJSON 是值接收者，值为零时永远序列化成 "0.00"，
// 「不填」在 JSON 上不存在。
//
// 取数优先级（按状态选来源，不是兜底）：
//  1. 有可支付 pending payment（定义在 PaymentService.GetLatestPayablePayment）→ 用它的
//     Amount：发起支付后 Amount = onlineAmount + fee（calculatePaymentAmounts 产出），已含手续费；
//  2. 没有 pending payment → total - wallet：此时还没建支付，必然无手续费。
//
// customerFeeEnabled 目前不影响结果，但保留参数作为显式断言：一旦开启客户手续费，
// 建单后就必须走分支 1 取 pending.Amount，否则前端显示会少算手续费。
func ResolveOnlineDueAmount(status string, total, wallet money.Amount, pending *paymentdomain.Payment, customerFeeEnabled bool) *money.Amount {
	if status != constants.OrderStatusPendingPayment {
		return nil
	}
	if pending != nil {
		due := pending.Amount
		return &due
	}
	if customerFeeEnabled {
		// 手续费已开启但还没建支付单：此刻未产生手续费，total-wallet 仍是正确的待付。
		// 这里显式保留分支，提示后续维护者：建单后务必走分支 1 取 pending.Amount。
	}
	due := money.FromDecimal(total.Decimal.Sub(wallet.Decimal))
	return &due
}
