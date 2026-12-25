package gormstore

import (
	"fmt"
	"testing"
	"time"

	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// setupCardSecretStoreTest 打开内存 SQLite 并迁移 card_secrets 表。
func setupCardSecretStoreTest(t *testing.T) (*Store, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:card_secret_tz_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&cardsecretdomain.Secret{}); err != nil {
		t.Fatalf("migrate card_secrets failed: %v", err)
	}
	return New(db), db
}

func seedAvailableSecret(t *testing.T, db *gorm.DB, productID uint) *cardsecretdomain.Secret {
	t.Helper()
	secret := &cardsecretdomain.Secret{
		ProductID: productID,
		Secret:    "CARD-TZ-0001",
		Status:    cardsecretdomain.StatusAvailable,
	}
	if err := db.Create(secret).Error; err != nil {
		t.Fatalf("seed secret failed: %v", err)
	}
	return secret
}

// loadNonUTCLocation 返回一个固定非 UTC 时区（+08:00）。避免依赖进程 TZ。
func loadNonUTCLocation(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("load Asia/Shanghai failed: %v", err)
	}
	if _, offset := time.Now().In(loc).Zone(); offset == 0 {
		t.Fatalf("Asia/Shanghai unexpectedly has zero offset")
	}
	return loc
}

// 传入的本地时间（非 UTC）在落库后必须是同一时刻、以 UTC 表示。
// 修复前：驱动按墙钟写入丢掉 +08:00 偏移，读回解释成 UTC，瞬间偏差 8 小时。
func TestWriteMethodsNormalizePassedTimeToUTC(t *testing.T) {
	loc := loadNonUTCLocation(t)
	// 构造本地墙钟时间（+08:00），其与 UTC 相差 8 小时。
	localTime := time.Date(2026, 1, 2, 3, 4, 5, 0, loc)
	if localTime.Location() == time.UTC {
		t.Fatalf("test fixture should be non-UTC")
	}

	t.Run("BatchUpdateStatus", func(t *testing.T) {
		store, db := setupCardSecretStoreTest(t)
		secret := seedAvailableSecret(t, db, 1)
		if _, err := store.BatchUpdateStatus([]uint{secret.ID}, cardsecretdomain.StatusUsed, localTime); err != nil {
			t.Fatalf("BatchUpdateStatus failed: %v", err)
		}
		got, err := store.GetByID(secret.ID)
		if err != nil || got == nil {
			t.Fatalf("reload failed: %v", err)
		}
		assertSameInstantUTC(t, "updated_at", localTime, got.UpdatedAt)
	})

	t.Run("Reserve", func(t *testing.T) {
		store, db := setupCardSecretStoreTest(t)
		secret := seedAvailableSecret(t, db, 1)
		if _, err := store.Reserve([]uint{secret.ID}, 99, localTime); err != nil {
			t.Fatalf("Reserve failed: %v", err)
		}
		got, err := store.GetByID(secret.ID)
		if err != nil || got == nil {
			t.Fatalf("reload failed: %v", err)
		}
		if got.ReservedAt == nil {
			t.Fatalf("reserved_at is nil")
		}
		assertSameInstantUTC(t, "reserved_at", localTime, *got.ReservedAt)
		assertSameInstantUTC(t, "updated_at", localTime, got.UpdatedAt)
	})

	t.Run("MarkUsed", func(t *testing.T) {
		store, db := setupCardSecretStoreTest(t)
		secret := seedAvailableSecret(t, db, 1)
		if _, err := store.MarkUsed([]uint{secret.ID}, 99, localTime); err != nil {
			t.Fatalf("MarkUsed failed: %v", err)
		}
		got, err := store.GetByID(secret.ID)
		if err != nil || got == nil {
			t.Fatalf("reload failed: %v", err)
		}
		if got.UsedAt == nil {
			t.Fatalf("used_at is nil")
		}
		assertSameInstantUTC(t, "used_at", localTime, *got.UsedAt)
		assertSameInstantUTC(t, "updated_at", localTime, got.UpdatedAt)
	})
}

func assertSameInstantUTC(t *testing.T, field string, want, got time.Time) {
	t.Helper()
	if !want.Equal(got) {
		t.Fatalf("%s instant mismatch: want %s (%s), got %s (%s)",
			field, want.UTC().Format(time.RFC3339), want.Location(), got.UTC().Format(time.RFC3339), got.Location())
	}
	if got.Location() != time.UTC {
		t.Fatalf("%s not stored in UTC: location=%s value=%s", field, got.Location(), got.Format(time.RFC3339))
	}
}
