package carthttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	cartapp "github.com/dujiao-next/internal/modules/cart/application"
	cartcontract "github.com/dujiao-next/internal/modules/cart/contract"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

func TestRespondCartItemUpdateError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "invalid fulfillment",
			err:  cartcontract.ErrFulfillmentInvalid,
			code: response.CodeBadRequest,
			msg:  "交付信息不合法",
		},
		{
			name: "manual stock insufficient",
			err:  cartcontract.ErrManualStockInsufficient,
			code: response.CodeBadRequest,
			msg:  "人工库存不足",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "更新订单失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/cart/items", nil)

			respondCartItemUpdateError(c, tt.err)

			if recorder.Code != http.StatusOK {
				t.Fatalf("HTTP status = %d, want %d", recorder.Code, http.StatusOK)
			}
			var body response.Response
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.StatusCode != tt.code {
				t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, tt.code, recorder.Body.String())
			}
			if body.Msg != tt.msg {
				t.Fatalf("msg = %q, want %q; body=%s", body.Msg, tt.msg, recorder.Body.String())
			}
		})
	}
}

type authSpyCartService struct {
	calls int
}

func (s *authSpyCartService) ListByUser(userID uint) ([]cartapp.ItemDetail, error) {
	s.calls++
	return nil, nil
}

func (s *authSpyCartService) UpsertItem(input cartapp.UpsertItemInput) error {
	s.calls++
	return nil
}

func (s *authSpyCartService) RemoveItem(userID, productID, skuID uint) error {
	s.calls++
	return nil
}

func (s *authSpyCartService) MergeItems(input cartapp.MergeItemsInput) ([]cartapp.MergeItemResult, error) {
	s.calls++
	return nil, nil
}

func (s *authSpyCartService) Clear(userID uint) error {
	s.calls++
	return nil
}

// 路由级鉴权：购物车全部接口注册在「需登录」分组下（internal/app/httpserver/routes_storefront.go
// 的 user 分组，带 UserJWTAuthMiddleware）。中间件正常工作时会把 user_id 注入上下文，
// 未登录请求根本进不到 handler。这里直接验证 handler 的第二道闸——拿不到 user_id 时
// 一律返回 401（统一响应体里 status_code=401）且不触碰 service，保证中间件回归时不会
// 静默以 userID=0 读写别人的购物车。
func TestCartRoutesRejectRequestsWithoutAuthenticatedUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/cart", ""},
		{http.MethodPost, "/cart/items", `{"product_id":1,"quantity":1}`},
		{http.MethodDelete, "/cart/items/1", ""},
		{http.MethodPost, "/cart/merge", `{"items":[{"product_id":1,"quantity":1}]}`},
		{http.MethodDelete, "/cart", ""},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			svc := &authSpyCartService{}
			handler := NewUserHandler(svc)
			engine := gin.New()
			RegisterUserRoutes(engine, handler)

			// 刻意不注入 user_id：模拟用户 JWT 中间件缺失 / 鉴权失败的情形。
			var reader *bytes.Reader
			if tc.body == "" {
				reader = bytes.NewReader(nil)
			} else {
				reader = bytes.NewReader([]byte(tc.body))
			}
			req := httptest.NewRequest(tc.method, tc.path, reader)
			req.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()

			engine.ServeHTTP(recorder, req)

			var body response.Response
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v (raw=%s)", err, recorder.Body.String())
			}
			if body.StatusCode != response.CodeUnauthorized {
				t.Fatalf("status_code = %d, want %d (unauthorized)", body.StatusCode, response.CodeUnauthorized)
			}
			if svc.calls != 0 {
				t.Fatalf("service must not be called for unauthenticated request, got %d calls", svc.calls)
			}
		})
	}
}
