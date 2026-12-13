package integrationtest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/constants"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// buyerNoteCreateService 捕获下单入参并按预设结果返回，用于验证 transport → application 的透传与错误映射。
type buyerNoteCreateService struct {
	userInput  orderhttp.CreateOrderInput
	guestInput orderhttp.CreateGuestOrderInput
	err        error
	created    *orderdomain.Order
}

func (s *buyerNoteCreateService) CreateOrder(input orderhttp.CreateOrderInput) (*orderdomain.Order, error) {
	s.userInput = input
	if s.err != nil {
		return nil, s.err
	}
	return s.order(), nil
}

func (s *buyerNoteCreateService) CreateGuestOrder(input orderhttp.CreateGuestOrderInput) (*orderdomain.Order, error) {
	s.guestInput = input
	if s.err != nil {
		return nil, s.err
	}
	return s.order(), nil
}

func (s *buyerNoteCreateService) order() *orderdomain.Order {
	if s.created != nil {
		return s.created
	}
	note := s.userInput.BuyerNote
	if note == "" {
		note = s.guestInput.BuyerNote
	}
	return &orderdomain.Order{
		OrderNo:     "NOTE-TEST-1",
		Status:      constants.OrderStatusPendingPayment,
		Currency:    "CNY",
		TotalAmount: money.FromDecimal(decimal.NewFromInt(1)),
		BuyerNote:   note,
	}
}

func postJSON(t *testing.T, handler gin.HandlerFunc, path string, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	handler(c)
	return recorder
}

func decodeResponse(t *testing.T, recorder *httptest.ResponseRecorder) response.Response {
	t.Helper()
	var body response.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, recorder.Body.String())
	}
	return body
}

// TestCreateOrderBuyerNoteTooLongReturnsBadRequest 覆盖验收判据「超长留言返回明确业务错误而不是 500」：
// 登录与游客两条路径都要映射为 400 + error.buyer_note_too_long 文案。
func TestCreateOrderBuyerNoteTooLongReturnsBadRequest(t *testing.T) {
	svc := &buyerNoteCreateService{err: fmt.Errorf("%w: %v", orderhttp.ErrBuyerNoteTooLong, errors.New("buyer note too long"))}
	handler := orderhttp.NewCreateHandler(svc, nil, nil, nil, nil)
	longNote := strings.Repeat("买", orderdomain.BuyerNoteMaxLength+1)

	recorder := postJSON(t, func(c *gin.Context) {
		c.Set("user_id", uint(7))
		handler.CreateOrder(c)
	}, "/api/v1/orders", `{"items":[{"product_id":1,"quantity":1}],"buyer_note":"`+longNote+`"}`)
	body := decodeResponse(t, recorder)
	if body.StatusCode != response.CodeBadRequest {
		t.Fatalf("user create: status_code = %d, want %d; body=%s", body.StatusCode, response.CodeBadRequest, recorder.Body.String())
	}
	if !strings.Contains(body.Msg, "500") {
		t.Fatalf("user create: message should name the limit, got %q", body.Msg)
	}

	svc.guestInput = orderhttp.CreateGuestOrderInput{}
	recorder = postJSON(t, handler.CreateGuestOrder, "/api/v1/guest/orders",
		`{"email":"g@example.com","order_password":"abcdef","items":[{"product_id":1,"quantity":1}],"buyer_note":"`+longNote+`"}`)
	body = decodeResponse(t, recorder)
	if body.StatusCode != response.CodeBadRequest {
		t.Fatalf("guest create: status_code = %d, want %d; body=%s", body.StatusCode, response.CodeBadRequest, recorder.Body.String())
	}
	if !strings.Contains(body.Msg, "500") {
		t.Fatalf("guest create: message should name the limit, got %q", body.Msg)
	}
}

// TestCreateOrderAndPayPassesBuyerNoteThrough 覆盖「登录与游客下单入参透传到应用层，原样（含 <script>）落到订单并回显」。
func TestCreateOrderAndPayPassesBuyerNoteThrough(t *testing.T) {
	note := `发顺丰 <script>alert("x")</script> "引号"`
	svc := &buyerNoteCreateService{}
	handler := orderhttp.NewCreateHandler(svc, nil, nil, nil, nil)

	recorder := postJSON(t, func(c *gin.Context) {
		c.Set("user_id", uint(7))
		handler.CreateOrder(c)
	}, "/api/v1/orders", `{"items":[{"product_id":1,"quantity":1}],"buyer_note":`+jsonString(note)+`}`)
	body := decodeResponse(t, recorder)
	if body.StatusCode != 0 { // response.Success 用 0 表示成功
		t.Fatalf("user create: unexpected status %d body=%s", body.StatusCode, recorder.Body.String())
	}
	if svc.userInput.BuyerNote != note {
		t.Fatalf("service input buyer_note = %q, want %q", svc.userInput.BuyerNote, note)
	}
	if got := dataString(t, body.Data, "buyer_note"); got != note {
		t.Fatalf("response buyer_note = %q, want verbatim %q", got, note)
	}

	svc2 := &buyerNoteCreateService{}
	handler2 := orderhttp.NewCreateHandler(svc2, nil, nil, nil, nil)
	recorder = postJSON(t, handler2.CreateGuestOrder, "/api/v1/guest/orders",
		`{"email":"g@example.com","order_password":"abcdef","items":[{"product_id":1,"quantity":1}],"buyer_note":`+jsonString(note)+`}`)
	body = decodeResponse(t, recorder)
	if body.StatusCode != 0 {
		t.Fatalf("guest create: unexpected status %d body=%s", body.StatusCode, recorder.Body.String())
	}
	if svc2.guestInput.BuyerNote != note {
		t.Fatalf("guest service input buyer_note = %q, want %q", svc2.guestInput.BuyerNote, note)
	}
	if got := dataString(t, body.Data, "buyer_note"); got != note {
		t.Fatalf("guest response buyer_note = %q, want verbatim %q", got, note)
	}
}

func jsonString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func dataString(t *testing.T, data interface{}, key string) string {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal data: %v", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	v, _ := m[key].(string)
	return v
}
