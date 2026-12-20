package presenter

import (
	"testing"

	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// 落点说明：internal/modules/order/domain 目录已达架构文件预算（5/5，见
// internal/architecture/order_handler_structure_test.go 的 assertDirectoryGoFileBudget），
// 放不下新的 _test.go；本模块内传输层 presenter 是唯一有余量的包，
// 故域方法 Order.OmitFulfillmentPayload 的行为单测落在同包的这里。

// TestOrderOmitFulfillmentPayloadClearsParentAndChildren 钉住列表口径：
// 父单与子单的交付内容明文都要清空，且不能凭空给无交付记录的单造出记录。
func TestOrderOmitFulfillmentPayloadClearsParentAndChildren(t *testing.T) {
	order := &orderdomain.Order{
		ID: 1,
		Fulfillment: &fulfillmentdomain.Fulfillment{
			Payload:       "CARD-PARENT-A\nCARD-PARENT-B",
			LogisticsJSON: jsonmap.JSON{"note": "CARD-PARENT-DELIVERY"},
		},
		Children: []orderdomain.Order{
			{
				ID: 2,
				Fulfillment: &fulfillmentdomain.Fulfillment{
					// type=manual 形态：payload 留空，明文只在 delivery_data。
					LogisticsJSON: jsonmap.JSON{"note": "CARD-CHILD-MANUAL"},
				},
			},
			{ID: 3}, // 无交付记录
		},
	}

	order.OmitFulfillmentPayload()

	if order.Fulfillment.Payload != "" {
		t.Fatalf("parent payload must be cleared, got %q", order.Fulfillment.Payload)
	}
	if order.Fulfillment.PayloadLineCount != 2 {
		t.Fatalf("parent payload_line_count want 2 got %d", order.Fulfillment.PayloadLineCount)
	}
	if order.Fulfillment.LogisticsJSON != nil {
		t.Fatalf("parent delivery_data must be cleared, got %v", order.Fulfillment.LogisticsJSON)
	}
	if order.Children[0].Fulfillment.LogisticsJSON != nil {
		t.Fatalf("child delivery_data must be cleared, got %v", order.Children[0].Fulfillment.LogisticsJSON)
	}
	if order.Children[0].Fulfillment.Payload != "" || order.Children[0].Fulfillment.PayloadLineCount != 0 {
		t.Fatalf("empty-payload child must stay empty without invented count")
	}
	if order.Children[1].Fulfillment != nil {
		t.Fatalf("child without fulfillment must stay nil, got %+v", order.Children[1].Fulfillment)
	}
}

// TestOrderOmitFulfillmentPayloadNilSafety nil 订单与无交付记录都不该 panic：
// 脱敏是清洗动作，不该改变任何一条订单的存在形态。
func TestOrderOmitFulfillmentPayloadNilSafety(t *testing.T) {
	var nilOrder *orderdomain.Order
	nilOrder.OmitFulfillmentPayload()

	order := &orderdomain.Order{ID: 4}
	order.OmitFulfillmentPayload()
	if order.Fulfillment != nil {
		t.Fatalf("fulfillment must stay nil, got %+v", order.Fulfillment)
	}
}
