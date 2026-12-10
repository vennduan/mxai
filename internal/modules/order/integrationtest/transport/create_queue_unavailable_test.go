package integrationtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// queueUnavailableOrderCreateService 模拟队列不可用的订单创建端口。
type queueUnavailableOrderCreateService struct{}

func (queueUnavailableOrderCreateService) CreateOrder(orderhttp.CreateOrderInput) (*orderdomain.Order, error) {
	return nil, orderhttp.ErrQueueUnavailable
}

func (queueUnavailableOrderCreateService) CreateGuestOrder(orderhttp.CreateGuestOrderInput) (*orderdomain.Order, error) {
	return nil, orderhttp.ErrQueueUnavailable
}

// TestUserCreateOrderReturnsReadableQueueUnavailable 覆盖用户下单路径：
// 队列不可用时必须返回 503 + 「队列服务不可用」文案，而不是回落到「创建订单失败」。
func TestUserCreateOrderReturnsReadableQueueUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)

	handler := orderhttp.NewCreateHandler(queueUnavailableOrderCreateService{}, nil, nil, nil, nil)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"items":[]}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", uint(7))

	handler.CreateOrder(c)

	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	if body.StatusCode != response.CodeServiceUnavailable {
		t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, response.CodeServiceUnavailable, recorder.Body.String())
	}
	if body.Msg == "" || body.Msg == "创建订单失败" {
		t.Fatalf("expected queue-specific message, got %q", body.Msg)
	}
}
