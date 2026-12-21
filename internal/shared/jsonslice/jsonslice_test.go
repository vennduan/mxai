package jsonslice

import (
	"reflect"
	"testing"
)

func TestStringsValueAndScan(t *testing.T) {
	value, err := (Strings{"alpha", "beta"}).Value()
	if err != nil {
		t.Fatalf("encode strings: %v", err)
	}
	var decoded Strings
	if err := decoded.Scan(value); err != nil {
		t.Fatalf("scan strings: %v", err)
	}
	if !reflect.DeepEqual(decoded, Strings{"alpha", "beta"}) {
		t.Fatalf("unexpected strings: %#v", decoded)
	}
	if err := decoded.Scan(nil); err != nil || decoded == nil || len(decoded) != 0 {
		t.Fatalf("nil scan must yield an empty non-nil slice: %#v err=%v", decoded, err)
	}
}

func TestUintsValueAndScan(t *testing.T) {
	value, err := (Uints{1, 2}).Value()
	if err != nil {
		t.Fatalf("encode uints: %v", err)
	}
	var decoded Uints
	if err := decoded.Scan(value); err != nil {
		t.Fatalf("scan uints: %v", err)
	}
	if !reflect.DeepEqual(decoded, Uints{1, 2}) {
		t.Fatalf("unexpected uints: %#v", decoded)
	}
}

func TestStringsScanStringReadsJSONText(t *testing.T) {
	var decoded Strings
	if err := decoded.Scan(`["alpha","beta"]`); err != nil {
		t.Fatalf("scan strings text: %v", err)
	}
	if !reflect.DeepEqual(decoded, Strings{"alpha", "beta"}) {
		t.Fatalf("unexpected strings: %#v", decoded)
	}
}

func TestStringsScanStringRejectsInvalidJSON(t *testing.T) {
	var decoded Strings
	if err := decoded.Scan(`["alpha",`); err == nil {
		t.Fatal("scan invalid strings text must return an error")
	}
}

func TestStringsScanUnknownTypeKeepsZeroValue(t *testing.T) {
	var decoded Strings
	if err := decoded.Scan(42); err != nil {
		t.Fatalf("scan unknown type must not fail: %v", err)
	}
	if decoded != nil {
		t.Fatalf("scan unknown type must not assign, got %#v", decoded)
	}
}

func TestUintsScanStringReadsJSONText(t *testing.T) {
	var decoded Uints
	if err := decoded.Scan(`[1,2,3]`); err != nil {
		t.Fatalf("scan uints text: %v", err)
	}
	if !reflect.DeepEqual(decoded, Uints{1, 2, 3}) {
		t.Fatalf("unexpected uints: %#v", decoded)
	}
}

func TestUintsScanStringRejectsInvalidJSON(t *testing.T) {
	var decoded Uints
	if err := decoded.Scan(`[1,`); err == nil {
		t.Fatal("scan invalid uints text must return an error")
	}
}

func TestUintsScanUnknownTypeKeepsZeroValue(t *testing.T) {
	var decoded Uints
	if err := decoded.Scan(42); err != nil {
		t.Fatalf("scan unknown type must not fail: %v", err)
	}
	if decoded != nil {
		t.Fatalf("scan unknown type must not assign, got %#v", decoded)
	}
}
