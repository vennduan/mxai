package upstream

import "testing"

func TestWireHeaderNames(t *testing.T) {
	// 上游 API 线协议头名必须与对外公告的 MxAI-* 一致，不能退回 Dujiao-Next-*。
	if HeaderApiKey != "MxAI-Api-Key" {
		t.Fatalf("HeaderApiKey want MxAI-Api-Key got %q", HeaderApiKey)
	}
	if HeaderTimestamp != "MxAI-Timestamp" {
		t.Fatalf("HeaderTimestamp want MxAI-Timestamp got %q", HeaderTimestamp)
	}
	if HeaderSignature != "MxAI-Signature" {
		t.Fatalf("HeaderSignature want MxAI-Signature got %q", HeaderSignature)
	}
}
