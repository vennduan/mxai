package sitehead

import (
	"errors"
	"testing"
	"time"

	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

type fakeStore struct {
	value jsonmap.JSON
	err   error
	calls int
}

func (s *fakeStore) GetByKey(key string) (jsonmap.JSON, bool, error) {
	s.calls++
	if s.err != nil {
		return nil, false, s.err
	}
	if s.value == nil {
		return nil, false, nil
	}
	return s.value, true, nil
}

func (s *fakeStore) Upsert(key string, value jsonmap.JSON) (jsonmap.JSON, error) {
	s.value = value
	return value, nil
}

func TestReader_CachesUntilTTL(t *testing.T) {
	store := &fakeStore{value: jsonmap.JSON{
		"brand": map[string]interface{}{
			"site_name":        "AISubs",
			"site_description": map[string]interface{}{"zh-CN": "desc v1"},
		},
	}}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	reader := New(settingsapp.NewService(store))
	reader.now = func() time.Time { return now }

	brand, err := reader.GetSiteHeadBrand()
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	if brand.SiteName != "AISubs" || brand.SiteDescription["zh-CN"] != "desc v1" {
		t.Fatalf("unexpected brand: %+v", brand)
	}

	// 改库但在 TTL 内：命中缓存，不查库，值不变。
	store.value = jsonmap.JSON{
		"brand": map[string]interface{}{
			"site_name":        "NewBrand",
			"site_description": map[string]interface{}{"zh-CN": "desc v2"},
		},
	}
	now = now.Add(defaultCacheTTL / 2)
	brand, err = reader.GetSiteHeadBrand()
	if err != nil {
		t.Fatalf("cached read: %v", err)
	}
	if brand.SiteName != "AISubs" {
		t.Fatalf("expected cached brand, got %+v", brand)
	}
	if store.calls != 1 {
		t.Fatalf("store calls = %d, want 1 within TTL", store.calls)
	}

	// 过 TTL 后重新读取，跟着设置变化。
	now = now.Add(defaultCacheTTL)
	brand, err = reader.GetSiteHeadBrand()
	if err != nil {
		t.Fatalf("after TTL read: %v", err)
	}
	if brand.SiteName != "NewBrand" || brand.SiteDescription["zh-CN"] != "desc v2" {
		t.Fatalf("expected refreshed brand, got %+v", brand)
	}
	if store.calls != 2 {
		t.Fatalf("store calls = %d, want 2 after TTL", store.calls)
	}
}

func TestReader_DoesNotCacheErrors(t *testing.T) {
	store := &fakeStore{err: errors.New("db down")}
	reader := New(settingsapp.NewService(store))

	for i := 0; i < 2; i++ {
		if _, err := reader.GetSiteHeadBrand(); err == nil {
			t.Fatalf("call %d: expected error", i+1)
		}
	}
	if store.calls != 2 {
		t.Fatalf("store calls = %d, want 2 (errors must not be cached)", store.calls)
	}
}

func TestReader_NilSettingsReturnsEmpty(t *testing.T) {
	reader := New(nil)
	brand, err := reader.GetSiteHeadBrand()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if brand.SiteName != "" || len(brand.SiteDescription) != 0 {
		t.Fatalf("expected empty brand, got %+v", brand)
	}
	var nilReader *Reader
	if _, err := nilReader.GetSiteHeadBrand(); err != nil {
		t.Fatalf("nil reader: %v", err)
	}
}

func TestReader_EmptySettingFallback(t *testing.T) {
	store := &fakeStore{value: jsonmap.JSON{}}
	reader := New(settingsapp.NewService(store))
	brand, err := reader.GetSiteHeadBrand()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if brand.SiteName != "" || len(brand.SiteDescription) != 0 {
		t.Fatalf("expected empty brand, got %+v", brand)
	}
}
