package integrationtest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	userauthhttp "github.com/dujiao-next/internal/modules/identity/userauth/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

type verifyDisabledTestSettings struct {
	emailVerificationEnabled bool
	registrationEnabled      bool
}

func (s verifyDisabledTestSettings) GetEmailVerificationEnabled(bool) (bool, error) {
	return s.emailVerificationEnabled, nil
}

func (s verifyDisabledTestSettings) GetRegistrationEnabled(bool) (bool, error) {
	return s.registrationEnabled, nil
}

type verifyDisabledTestAuth struct {
	called bool
}

func (a *verifyDisabledTestAuth) SendVerifyCode(context.Context, string, string, string, string) error {
	a.called = true
	return nil
}

func newVerifyDisabledTestContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, recorder
}

// 关闭邮箱验证时，即使绕过 UI 直接调 API，也必须返回带文案的业务错误，而不是静默发送。
func TestSendUserVerifyCodeRejectsWhenEmailVerificationDisabled(t *testing.T) {
	auth := &verifyDisabledTestAuth{}
	handler := userauthhttp.NewUserVerifyHandler(
		verifyDisabledTestSettings{emailVerificationEnabled: false, registrationEnabled: true},
		nil,
		auth,
	)

	c, recorder := newVerifyDisabledTestContext(`{"email":"buyer@example.com","purpose":"reset"}`)
	handler.SendUserVerifyCode(c)

	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if body.StatusCode != response.CodeForbidden {
		t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, response.CodeForbidden, recorder.Body.String())
	}
	if body.Msg == "" {
		t.Fatalf("msg must be non-empty; body=%s", recorder.Body.String())
	}
	if auth.called {
		t.Fatal("SendVerifyCode must not be called when email verification is disabled")
	}
}

// 开启邮箱验证时流程照常，回归不受影响。
func TestSendUserVerifyCodeAllowsWhenEmailVerificationEnabled(t *testing.T) {
	auth := &verifyDisabledTestAuth{}
	handler := userauthhttp.NewUserVerifyHandler(
		verifyDisabledTestSettings{emailVerificationEnabled: true, registrationEnabled: true},
		nil,
		auth,
	)

	c, recorder := newVerifyDisabledTestContext(`{"email":"buyer@example.com","purpose":"reset"}`)
	handler.SendUserVerifyCode(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if body.StatusCode != response.CodeOK {
		t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, response.CodeOK, recorder.Body.String())
	}
	if !auth.called {
		t.Fatal("SendVerifyCode should be called when email verification is enabled")
	}
}
