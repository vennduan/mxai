package persistence_test

import (
	"fmt"
	"testing"
	"time"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// jsonTextRow 模拟 products 表上的 json 列集合：
// jsonmap.JSON / jsonslice.Strings / jsonslice.Uints / WholesalePriceTiers。
type jsonTextRow struct {
	ID        uint                              `gorm:"primaryKey"`
	Payload   jsonmap.JSON                      `gorm:"type:json"`
	Names     jsonslice.Strings                 `gorm:"type:json"`
	Counts    jsonslice.Uints                   `gorm:"type:json"`
	Wholesale productdomain.WholesalePriceTiers `gorm:"type:json"`
}

func (jsonTextRow) TableName() string {
	return "json_text_rows"
}

func openJSONTextDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:json_text_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&jsonTextRow{}); err != nil {
		t.Fatalf("migrate json text table failed: %v", err)
	}
	return db
}

func columnType(t *testing.T, db *gorm.DB, id uint, column string) string {
	t.Helper()
	var storage string
	query := fmt.Sprintf("SELECT typeof(%s) FROM json_text_rows WHERE id = ?", column)
	if err := db.Raw(query, id).Scan(&storage).Error; err != nil {
		t.Fatalf("read typeof(%s) failed: %v", column, err)
	}
	return storage
}

// TestJSONColumnsReadBackTextWrittenByRawSQL 证明外部直写 TEXT 的 json 列
// 能被正确读出（现状是静默读成空 map / 空切片）。
func TestJSONColumnsReadBackTextWrittenByRawSQL(t *testing.T) {
	db := openJSONTextDB(t)

	if err := db.Exec(
		`INSERT INTO json_text_rows (id, payload, names, counts, wholesale) VALUES (?, ?, ?, ?, ?)`,
		1,
		`{"enabled":true,"name":"storefront"}`,
		`["alpha","beta"]`,
		`[1,2,3]`,
		`[{"sku_code":"SKU-1","min_quantity":2,"unit_price":"10.00"}]`,
	).Error; err != nil {
		t.Fatalf("insert raw SQL text row failed: %v", err)
	}

	if storage := columnType(t, db, 1, "payload"); storage != "text" {
		t.Fatalf("raw SQL insert must stay TEXT, got typeof=%s", storage)
	}

	var row jsonTextRow
	if err := db.First(&row, 1).Error; err != nil {
		t.Fatalf("read raw SQL text row failed: %v", err)
	}

	if enabled, ok := row.Payload["enabled"].(bool); !ok || !enabled {
		t.Fatalf("payload must be parsed from TEXT, got %#v", row.Payload)
	}
	if name, ok := row.Payload["name"].(string); !ok || name != "storefront" {
		t.Fatalf("payload must be parsed from TEXT, got %#v", row.Payload)
	}
	if len(row.Names) != 2 || row.Names[0] != "alpha" || row.Names[1] != "beta" {
		t.Fatalf("names must be parsed from TEXT, got %#v", row.Names)
	}
	if len(row.Counts) != 3 || row.Counts[0] != 1 || row.Counts[2] != 3 {
		t.Fatalf("counts must be parsed from TEXT, got %#v", row.Counts)
	}
	if len(row.Wholesale) != 1 {
		t.Fatalf("wholesale prices must be parsed from TEXT, got %#v", row.Wholesale)
	}
	if row.Wholesale[0].SKUCode != "SKU-1" || row.Wholesale[0].MinQuantity != 2 {
		t.Fatalf("wholesale prices must be parsed from TEXT, got %#v", row.Wholesale[0])
	}
}

// TestJSONColumnsRejectTextThatIsNotJSON 证明 TEXT 里不是合法 JSON 时
// Scan 返回错误，而不是静默读成空集合。
func TestJSONColumnsRejectTextThatIsNotJSON(t *testing.T) {
	db := openJSONTextDB(t)

	if err := db.Exec(
		`INSERT INTO json_text_rows (id, payload, names, counts, wholesale) VALUES (?, ?, ?, ?, ?)`,
		2,
		`not-json`,
		`not-json`,
		`not-json`,
		`not-json`,
	).Error; err != nil {
		t.Fatalf("insert raw SQL text row failed: %v", err)
	}

	var row jsonTextRow
	err := db.First(&row, 2).Error
	if err == nil {
		t.Fatal("reading a non-JSON TEXT column must fail loudly")
	}
	t.Logf("read non-JSON TEXT row failed as expected: %v", err)
}

// TestJSONColumnsRoundTripThroughDriver 对照用例：走 Go 侧正常路径
// （Value() -> []byte）写入的 json 列读回不受本改动影响。
func TestJSONColumnsRoundTripThroughDriver(t *testing.T) {
	db := openJSONTextDB(t)

	if err := db.Create(&jsonTextRow{
		ID:        3,
		Payload:   jsonmap.JSON{"enabled": true},
		Names:     jsonslice.Strings{"alpha"},
		Counts:    jsonslice.Uints{7},
		Wholesale: productdomain.WholesalePriceTiers{{SKUCode: "SKU-2", MinQuantity: 3}},
	}).Error; err != nil {
		t.Fatalf("create row via GORM failed: %v", err)
	}

	if storage := columnType(t, db, 3, "payload"); storage != "blob" {
		t.Fatalf("GORM write must stay blob, got typeof=%s", storage)
	}

	var row jsonTextRow
	if err := db.First(&row, 3).Error; err != nil {
		t.Fatalf("read GORM written row failed: %v", err)
	}
	if enabled, ok := row.Payload["enabled"].(bool); !ok || !enabled {
		t.Fatalf("payload must be parsed from blob, got %#v", row.Payload)
	}
	if len(row.Names) != 1 || row.Names[0] != "alpha" {
		t.Fatalf("names must be parsed from blob, got %#v", row.Names)
	}
	if len(row.Counts) != 1 || row.Counts[0] != 7 {
		t.Fatalf("counts must be parsed from blob, got %#v", row.Counts)
	}
	if len(row.Wholesale) != 1 || row.Wholesale[0].SKUCode != "SKU-2" {
		t.Fatalf("wholesale prices must be parsed from blob, got %#v", row.Wholesale)
	}
}
