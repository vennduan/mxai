package domain

import (
	"strings"
	"testing"
)

// TestStripPayloadClearsPlaintextKeepsLineCount 钉住「不回明文、只回行数」：
// payload 就是卡密明文按行拼接，脱敏后必须清空，行数留在 payload_line_count
// （运营仍能判断这单交付了多少条卡密，列表页不需要明文）。
func TestStripPayloadClearsPlaintextKeepsLineCount(t *testing.T) {
	f := &Fulfillment{Payload: strings.Join([]string{"CARD-A", "CARD-B", "CARD-C"}, "\n")}

	f.StripPayload()

	if f.Payload != "" {
		t.Fatalf("payload must be cleared, got %q", f.Payload)
	}
	if f.PayloadLineCount != 3 {
		t.Fatalf("payload_line_count want 3 got %d", f.PayloadLineCount)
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
