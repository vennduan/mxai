package uploadhttp

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	uploadapp "github.com/dujiao-next/internal/modules/upload/application"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// countingStore 记录 save 调用，用来断言被拒的上传确实没有落盘。
type countingStore struct {
	files []string
}

func (s *countingStore) Save(input uploadcontract.StoreInput) (string, error) {
	if _, err := io.ReadAll(input.Source); err != nil {
		return "", err
	}
	s.files = append(s.files, input.Filename)
	return "/uploads/" + input.Scene + "/" + input.Year + "/" + input.Month + "/" + input.Filename, nil
}

func (s *countingStore) Remove(string) error { return nil }

// telegramUploadPolicy 使用默认图片白名单，验证 telegram 场景不走默认策略、而是走自己的白名单。
func telegramUploadPolicy() uploadapp.Policy {
	return uploadapp.Policy{
		MaxSize:           10 * 1024 * 1024,
		AllowedTypes:      []string{"image/jpeg", "image/png"},
		AllowedExtensions: []string{".jpg", ".jpeg", ".png"},
		MaxWidth:          4096,
		MaxHeight:         4096,
	}
}

func newUploadRequest(t *testing.T, filename, scene string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	body := bytes.NewBuffer(nil)
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if scene != "" {
		if err := writer.WriteField("scene", scene); err != nil {
			t.Fatalf("write scene: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	return body, writer.FormDataContentType()
}

// TestUploadTelegramSceneRejectsHTML 断言 telegram 场景上传 .html 被拒（业务 4xx），且文件不落盘。
func TestUploadTelegramSceneRejectsHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &countingStore{}
	svc := uploadapp.NewService(telegramUploadPolicy(), store)
	handler := NewAdminHandler(svc, &recordingMediaRecorder{})

	body, contentType := newUploadRequest(t, "evil.html", "telegram", []byte("<html><body><script>alert(1)</script></body></html>"))
	req := httptest.NewRequest(http.MethodPost, "/admin/upload", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	handler.UploadFile(c)

	var got response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v body=%s", err, w.Body.String())
	}
	if got.StatusCode != response.CodeBadRequest {
		t.Fatalf("telegram .html upload must be rejected with business 400, got %d body=%s", got.StatusCode, w.Body.String())
	}
	if len(store.files) != 0 {
		t.Fatalf("rejected .html must not be written to /uploads, got files: %v", store.files)
	}
}

// TestUploadTelegramSceneAllowsWhitelistedDocument 断言 telegram 场景上传白名单内的文档仍成功（不误伤）。
func TestUploadTelegramSceneAllowsWhitelistedDocument(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &countingStore{}
	svc := uploadapp.NewService(telegramUploadPolicy(), store)
	handler := NewAdminHandler(svc, &recordingMediaRecorder{})

	pdf := []byte("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	body, contentType := newUploadRequest(t, "notice.pdf", "telegram", pdf)
	req := httptest.NewRequest(http.MethodPost, "/admin/upload", body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	handler.UploadFile(c)

	var got response.Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v body=%s", err, w.Body.String())
	}
	if got.StatusCode != response.CodeOK {
		t.Fatalf("whitelisted .pdf must upload successfully, got %d body=%s", got.StatusCode, w.Body.String())
	}
	if len(store.files) != 1 {
		t.Fatalf("expected exactly one file written for legal telegram upload, got %v", store.files)
	}
}
