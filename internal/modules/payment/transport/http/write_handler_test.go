package paymenthttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/shared/money"
)

func TestRespondPaymentCreateError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "gateway response invalid",
			err:  ErrPaymentGatewayResponseInvalid,
			code: response.CodeBadRequest,
			msg:  "支付网关响应异常",
		},
		{
			name: "recharge channel not allowed",
			err:  ErrPaymentChannelNotAllowedForRecharge,
			code: response.CodeBadRequest,
			msg:  "钱包充值不支持此支付渠道",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "创建支付失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder := newResponseTestContext()

			respondPaymentCreateError(c, tt.err)

			assertErrorResponse(t, recorder, tt.code, tt.msg)
		})
	}
}

func TestRespondPaymentCaptureError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "amount mismatch",
			err:  ErrPaymentAmountMismatch,
			code: response.CodeBadRequest,
			msg:  "支付金额不匹配",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "支付回调处理失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, recorder := newResponseTestContext()

			respondPaymentCaptureError(c, tt.err)

			assertErrorResponse(t, recorder, tt.code, tt.msg)
		})
	}
}

func newResponseTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
	return c, recorder
}

func assertErrorResponse(t *testing.T, recorder *httptest.ResponseRecorder, wantCode int, wantMsg string) {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.StatusCode != wantCode {
		t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, wantCode, recorder.Body.String())
	}
	if body.Msg != wantMsg {
		t.Fatalf("msg = %q, want %q; body=%s", body.Msg, wantMsg, recorder.Body.String())
	}
}

// stubUserOrders 返回固定订单（带币种），用于验证响应里的 currency 回填。
type stubUserOrders struct {
	order *orderdomain.Order
}

func (s stubUserOrders) GetOrderByUserOrderNoForTenant(reseller.TenantContext, string, uint) (*orderdomain.Order, error) {
	return s.order, nil
}

func (s stubUserOrders) GetOrderByUserForTenant(reseller.TenantContext, uint, uint) (*orderdomain.Order, error) {
	return s.order, nil
}

type stubGuestOrders struct{}

func (stubGuestOrders) GetOrderByGuestOrderNoForTenant(reseller.TenantContext, string, string, string) (*orderdomain.Order, error) {
	return nil, ErrGuestOrderNotFound
}

func (stubGuestOrders) GetOrderByGuestForTenant(reseller.TenantContext, uint, string, string) (*orderdomain.Order, error) {
	return nil, ErrGuestOrderNotFound
}

// stubPaymentWriter 模拟钱包全额抵扣分支：订单已付清，不返回 Payment 记录。
type stubPaymentWriter struct {
	result *CreatePaymentResult
}

func (s stubPaymentWriter) CreatePayment(CreatePaymentInput) (*CreatePaymentResult, error) {
	return s.result, nil
}

func (s stubPaymentWriter) GetPayment(uint) (*paymentdomain.Payment, error) {
	return nil, ErrPaymentNotFound
}

func (s stubPaymentWriter) CapturePayment(CapturePaymentInput) (*paymentdomain.Payment, error) {
	return nil, ErrPaymentNotFound
}

// TestCreatePaymentWalletFullResponseCarriesOrderCurrency 钱包全额抵扣下单后，
// 响应里 currency 必须回填订单币种（不能是空串），否则前端拿到空币种渲染。
func TestCreatePaymentWalletFullResponseCarriesOrderCurrency(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := NewWriteHandler(
		stubGuestOrders{},
		stubUserOrders{order: &orderdomain.Order{
			ID:       7,
			OrderNo:  "DJWALLETFULL001",
			Currency: "CNY",
		}},
		stubPaymentWriter{result: &CreatePaymentResult{
			OrderPaid:        true,
			WalletPaidAmount: money.FromDecimal(decimal.NewFromInt(50)),
			OnlinePayAmount:  money.FromDecimal(decimal.Zero),
		}},
	)

	engine := gin.New()
	engine.POST("/api/v1/user/payments", func(c *gin.Context) {
		c.Set("user_id", uint(9))
		handler.CreatePayment(c)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/user/payments",
		bytes.NewBufferString(`{"order_no":"DJWALLETFULL001","use_balance":true}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)

	t.Logf("响应 JSON: %s", recorder.Body.String())

	if recorder.Code != http.StatusOK {
		t.Fatalf("http status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var payload struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			OrderPaid     bool   `json:"order_paid"`
			Currency      string `json:"currency"`
			PayableAmount string `json:"payable_amount"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if payload.StatusCode != 0 {
		t.Fatalf("status_code = %d, want 0; body=%s", payload.StatusCode, recorder.Body.String())
	}
	if !payload.Data.OrderPaid {
		t.Fatalf("order_paid = false, want true; body=%s", recorder.Body.String())
	}
	if payload.Data.Currency != "CNY" {
		t.Fatalf("currency = %q, want %q; body=%s", payload.Data.Currency, "CNY", recorder.Body.String())
	}
}

// TestCreatePaymentOnlineKeepsPaymentCurrency 在线支付分支的 currency 是结算币种，
// 不能被订单币种覆盖。
func TestCreatePaymentOnlineKeepsPaymentCurrency(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := NewWriteHandler(
		stubGuestOrders{},
		stubUserOrders{order: &orderdomain.Order{
			ID:       8,
			OrderNo:  "DJONLINE001",
			Currency: "CNY",
		}},
		stubPaymentWriter{result: &CreatePaymentResult{
			Payment: &paymentdomain.Payment{
				ID:       11,
				Currency: "GBP",
				Amount:   money.FromDecimal(decimal.NewFromInt(10)),
			},
			WalletPaidAmount: money.FromDecimal(decimal.Zero),
			OnlinePayAmount:  money.FromDecimal(decimal.NewFromInt(10)),
		}},
	)

	engine := gin.New()
	engine.POST("/api/v1/user/payments", func(c *gin.Context) {
		c.Set("user_id", uint(9))
		handler.CreatePayment(c)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/user/payments",
		bytes.NewBufferString(`{"order_no":"DJONLINE001","channel_id":3}`))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)

	t.Logf("响应 JSON: %s", recorder.Body.String())

	var payload struct {
		Data struct {
			Currency string `json:"currency"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if payload.Data.Currency != "GBP" {
		t.Fatalf("currency = %q, want %q; body=%s", payload.Data.Currency, "GBP", recorder.Body.String())
	}
}
