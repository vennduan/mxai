package domain

import (
	"strings"
	"testing"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

// TestStripPayloadClearsPlaintextKeepsLineCount 钉住「不回明文、只回行数」：
// payload 就是卡密明文按行拼接，脱敏后必须清空，行数留在 payload_line_count
// （运营仍能判断这单交付了多少条卡密，列表页不需要明文）。
// delivery_data 必须一并清空：手动交付的 payload 本就从它的
// note / entries[].key / entries[].value 拼出，同一份明文两个字段各存一份，
// 只清 payload 等于换个 key 继续泄。
func TestStripPayloadClearsPlaintextKeepsLineCount(t *testing.T) {
	f := &Fulfillment{
		Payload: strings.Join([]string{"CARD-A", "CARD-B", "CARD-C"}, "\n"),
		LogisticsJSON: jsonmap.JSON{
			"note":    "CARD-NOTE-PLAINTEXT",
			"entries": []jsonmap.JSON{{"key": "卡号", "value": "CARD-ENTRY-PLAINTEXT"}},
		},
	}

	f.StripPayload()

	if f.Payload != "" {
		t.Fatalf("payload must be cleared, got %q", f.Payload)
	}
	if f.PayloadLineCount != 3 {
		t.Fatalf("payload_line_count want 3 got %d", f.PayloadLineCount)
	}
	if f.LogisticsJSON != nil {
		t.Fatalf("delivery_data must be cleared, got %v", f.LogisticsJSON)
	}
}

// TestStripPayloadClearsDeliveryDataWithoutPayload 钉住 type=manual 且 payload 留空、
// 明文只在 delivery_data 里的形态（CreateManual 只在 payload 为空时才从
// delivery_data 现拼，存量数据两种形态都有）：payload 为空也必须清 delivery_data，
// 且不能凭空造出行数。
func TestStripPayloadClearsDeliveryDataWithoutPayload(t *testing.T) {
	f := &Fulfillment{
		LogisticsJSON: jsonmap.JSON{"note": "CARD-MANUAL-ONLY"},
	}

	f.StripPayload()

	if f.LogisticsJSON != nil {
		t.Fatalf("delivery_data must be cleared, got %v", f.LogisticsJSON)
	}
	if f.Payload != "" {
		t.Fatalf("payload must stay empty, got %q", f.Payload)
	}
	if f.PayloadLineCount != 0 {
		t.Fatalf("payload_line_count want 0 got %d", f.PayloadLineCount)
	}
}

// TestStripPayloadEmptyPayloadKeepsZeroCount 空交付内容不应凭空造出一行，
// nil 接收者也不该 panic（脱敏是无脑清洗，不是业务分支）。
func TestStripPayloadEmptyPayloadKeepsZeroCount(t *testing.T) {
	f := &Fulfillment{}
	f.StripPayload()
	if f.Payload != "" {
		t.Fatalf("payload must stay empty, got %q", f.Payload)
	}
	if f.PayloadLineCount != 0 {
		t.Fatalf("payload_line_count want 0 got %d", f.PayloadLineCount)
	}

	var nilFulfillment *Fulfillment
	nilFulfillment.StripPayload()
}
