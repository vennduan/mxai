package application

import (
	"errors"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/modules/upload/contract"
)

// assertRejected 断言上传被拒绝，且拒绝发生在落盘之前（store 里没有任何文件）。
// 用 Errorf 而非 Fatalf：单个用例要把多个文件的判定都跑出来，红态输出才看得到全貌。
func assertRejected(t *testing.T, svc *Service, store *recordingStore, filename string, content []byte, scene string) error {
	t.Helper()
	fh := createMultipartFile(t, filename, content)
	_, err := svc.SaveFileWithMeta(fh, scene)
	if err == nil {
		t.Errorf("expected upload %s (scene=%s) to be rejected, got success", filename, scene)
	} else {
		var validationErr *contract.ValidationError
		if !errors.As(err, &validationErr) {
			t.Errorf("expected contract.ValidationError, got %T: %v", err, err)
		}
	}
	if remaining := store.remaining(); len(remaining) != 0 {
		t.Errorf("expected nothing written to store, got %v", remaining)
	}
	return err
}

// TestUploadServiceRejectsWhenAllowedExtensionsEmpty 白名单（扩展名）为空 ⇒ 必须拒绝，不得放行。
func TestUploadServiceRejectsWhenAllowedExtensionsEmpty(t *testing.T) {
	policy := Policy{
		MaxSize: 10 * 1024 * 1024,
		// MIME 白名单仍在，且覆盖 text/plain：这样「只有扩展名白名单被置空」时，
		// 改动前的实现会真的把 .txt 放行并写入 store（fail-open 的可观测证据）。
		AllowedTypes:      []string{"image/jpeg", "image/png", "text/plain; charset=utf-8"},
		AllowedExtensions: []string{},
	}
	// 足够长的纯文本，让 http.DetectContentType 判定为 text/plain; charset=utf-8
	textPayload := []byte(strings.Repeat("hello world, this is a plain text file. ", 40))
	for _, scene := range []string{"common", "product", "post", "banner", "editor", "category", "reseller"} {
		t.Run(scene, func(t *testing.T) {
			store := newRecordingStore()
			svc := NewService(policy, store)

			err := assertRejected(t, svc, store, "evil.html", []byte("<html><script>alert(1)</script></html>"), scene)
			if err != nil && !strings.Contains(err.Error(), "upload.allowed_extensions") {
				t.Errorf("error should point at the missing config key, got %v", err)
			}

			// .txt 同样必须被拒：白名单缺失时一律拒绝
			err = assertRejected(t, svc, store, "note.txt", textPayload, scene)
			if err != nil && !strings.Contains(err.Error(), "upload.allowed_extensions") {
				t.Errorf("error should point at the missing config key, got %v", err)
			}
		})
	}
}

// TestUploadServiceRejectsWhenAllowedTypesEmpty 白名单（MIME）为空 ⇒ 必须拒绝，不得放行。
func TestUploadServiceRejectsWhenAllowedTypesEmpty(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{},
		AllowedExtensions: []string{".txt", ".jpg", ".png"},
	}
	textPayload := []byte(strings.Repeat("hello world, this is a plain text file. ", 40))
	for _, scene := range []string{"common", "product", "post"} {
		t.Run(scene, func(t *testing.T) {
			store := newRecordingStore()
			svc := NewService(policy, store)

			err := assertRejected(t, svc, store, "note.txt", textPayload, scene)
			if err != nil && !strings.Contains(err.Error(), "upload.allowed_types") {
				t.Errorf("error should point at the missing config key, got %v", err)
			}
		})
	}
}

// TestUploadServiceRejectsWhenBothWhitelistsEmpty 两个白名单都为空 ⇒ 必须拒绝。
func TestUploadServiceRejectsWhenBothWhitelistsEmpty(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      nil,
		AllowedExtensions: nil,
	}
	store := newRecordingStore()
	svc := NewService(policy, store)

	err := assertRejected(t, svc, store, "payload.html", []byte("<html></html>"), "common")
	if err != nil && !strings.Contains(err.Error(), "upload.allowed_extensions") {
		t.Errorf("error should point at the missing config key, got %v", err)
	}
}

// TestUploadServiceTreatsBlankWhitelistAsMissing 白名单里只有空串项 ⇒ 同样按「白名单缺失」拒绝。
func TestUploadServiceTreatsBlankWhitelistAsMissing(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg"},
		AllowedExtensions: []string{" "},
	}
	store := newRecordingStore()
	svc := NewService(policy, store)

	err := assertRejected(t, svc, store, "evil.html", []byte("<html></html>"), "common")
	if err != nil && !strings.Contains(err.Error(), "upload.allowed_extensions") {
		t.Errorf("error should point at the missing config key, got %v", err)
	}
}

// TestUploadServiceTelegramSceneIgnoresEmptyPolicyWhitelist telegram 场景走代码内置白名单，
// 即使配置里的白名单为空也必须保持原行为（逐字不变）。
func TestUploadServiceTelegramSceneIgnoresEmptyPolicyWhitelist(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      nil,
		AllowedExtensions: nil,
	}
	store := newRecordingStore()
	svc := NewService(policy, store)

	// .zip 在 telegram 专属白名单内 ⇒ 放行
	fh := createMultipartFile(t, "demo.zip", []byte("fake zip content"))
	result, err := svc.SaveFileWithMeta(fh, "telegram")
	if err != nil {
		t.Fatalf("telegram scene upload should still succeed, got %v", err)
	}
	if !strings.HasSuffix(result.URL, ".zip") {
		t.Fatalf("expected .zip stored path, got %s", result.URL)
	}

	// .html 不在 telegram 专属白名单内 ⇒ 仍然拒绝（与改动前一致）
	store2 := newRecordingStore()
	svc2 := NewService(policy, store2)
	err = assertRejected(t, svc2, store2, "evil.html", []byte("<html></html>"), "telegram")
	if err != nil && strings.Contains(err.Error(), "配置缺失") {
		t.Fatalf("telegram scene must not report missing config, got %v", err)
	}
}

// TestUploadServiceAcceptsFileWithDefaultWhitelist 默认白名单下正常放行（不回归）。
func TestUploadServiceAcceptsFileWithDefaultWhitelist(t *testing.T) {
	policy := Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg", "image/png", "image/gif", "image/webp"},
		AllowedExtensions: []string{".jpg", ".jpeg", ".png", ".gif", ".webp"},
	}
	store := newRecordingStore()
	svc := NewService(policy, store)

	fh := createMultipartFile(t, "photo.png", encodePNG(t, noisyImage(t, 8, 8)))
	if _, err := svc.SaveFileWithMeta(fh, "product"); err != nil {
		t.Fatalf("default whitelist upload should succeed, got %v", err)
	}
	if len(store.remaining()) == 0 {
		t.Fatalf("expected file written to store")
	}
}
