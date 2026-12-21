package persistence_test

import (
	"testing"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
)

// 批发价阶梯的 Scan 与 jsonmap/jsonslice 同形：只认 []byte，
// 外部直写 TEXT 的行会被静默读成「无阶梯」。这里逐类锁住读侧语义。

func TestWholesalePriceTiersScanBytesReadsJSON(t *testing.T) {
	var tiers productdomain.WholesalePriceTiers
	if err := tiers.Scan([]byte(`[{"sku_code":"SKU-1","min_quantity":2,"unit_price":"10.00"}]`)); err != nil {
		t.Fatalf("scan bytes: %v", err)
	}
	if len(tiers) != 1 {
		t.Fatalf("unexpected tiers: %#v", tiers)
	}
	if tiers[0].SKUCode != "SKU-1" || tiers[0].MinQuantity != 2 {
		t.Fatalf("unexpected tier: %#v", tiers[0])
	}
}

func TestWholesalePriceTiersScanStringReadsJSON(t *testing.T) {
	var tiers productdomain.WholesalePriceTiers
	if err := tiers.Scan(`[{"sku_code":"SKU-1","min_quantity":2,"unit_price":"10.00"}]`); err != nil {
		t.Fatalf("scan string: %v", err)
	}
	if len(tiers) != 1 {
		t.Fatalf("unexpected tiers: %#v", tiers)
	}
	if tiers[0].SKUCode != "SKU-1" || tiers[0].MinQuantity != 2 {
		t.Fatalf("unexpected tier: %#v", tiers[0])
	}
	if tiers[0].UnitPrice.String() != "10.00" {
		t.Fatalf("unexpected tier price: %#v", tiers[0].UnitPrice)
	}
}

func TestWholesalePriceTiersScanStringRejectsInvalidJSON(t *testing.T) {
	var tiers productdomain.WholesalePriceTiers
	if err := tiers.Scan(`[{"sku_code":`); err == nil {
		t.Fatal("scan invalid JSON text must return an error")
	}
}

func TestWholesalePriceTiersScanNilYieldsEmptyTiers(t *testing.T) {
	tiers := productdomain.WholesalePriceTiers{{SKUCode: "stale"}}
	if err := tiers.Scan(nil); err != nil {
		t.Fatalf("scan nil: %v", err)
	}
	if len(tiers) != 0 {
		t.Fatalf("scan nil must yield empty tiers, got %#v", tiers)
	}
}

func TestWholesalePriceTiersScanUnknownTypeYieldsEmptyTiers(t *testing.T) {
	tiers := productdomain.WholesalePriceTiers{{SKUCode: "stale"}}
	if err := tiers.Scan(42); err != nil {
		t.Fatalf("scan unknown type must not fail: %v", err)
	}
	if len(tiers) != 0 {
		t.Fatalf("scan unknown type must yield empty tiers, got %#v", tiers)
	}
}
