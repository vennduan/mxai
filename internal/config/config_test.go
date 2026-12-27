package config

import (
	"testing"
)

// TestDefaultDSNIsMxai 默认 SQLite DSN 必须跟仓库品牌走：不加显式 dsn 时
// 回落到 ./db/mxai.db，绝对不能静默指回上游的 dujiao.db（只改这段会影响
// 所有未显式配置 database.dsn 的部署）。
func TestDefaultDSNIsMxai(t *testing.T) {
	cfg := Load()
	if cfg.Database.Driver != "sqlite" {
		t.Fatalf("expected default driver sqlite, got %q", cfg.Database.Driver)
	}
	if cfg.Database.DSN != "./db/mxai.db" {
		t.Fatalf("expected default DSN ./db/mxai.db, got %q", cfg.Database.DSN)
	}
}
