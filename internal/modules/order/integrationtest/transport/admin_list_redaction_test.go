package integrationtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// listSecretMarker 是本文件造的假卡密标记串：列表响应体里出现它即代表明文外泄。
const listSecretMarker = "CARD-SECRET-LIST-PLAINTEXT"

// listParentSecretLines 父单交付内容行数（> 详情端 100 行截断阈值，
// 用来同时验证「列表不回明文」与「详情端仍按原口径截断」两件事）。
const listParentSecretLines = 120

// listChildSecretLines 子单交付内容行数。
const listChildSecretLines = 3

// listAdminQuery 把真 OrderService 接到后台列表端口上（与 internal/bootstrap/order/adapters.go 同口径）。
type listAdminQuery struct {
	svc *orderapp.OrderService
}

func (q *listAdminQuery) ListOrdersForAdmin(filter orderhttp.OrderListFilter) ([]orderdomain.Order, int64, error) {
	return q.svc.ListOrdersForAdmin(ordercontract.ListFilter{
		Page: filter.Page, PageSize: filter.PageSize, UserID: filter.UserID,
		UserKeyword: filter.UserKeyword, Status: filter.Status, OrderNo: filter.OrderNo,
		GuestEmail: filter.GuestEmail, ProductKeyword: filter.ProductKeyword,
		CreatedFrom: filter.CreatedFrom, CreatedTo: filter.CreatedTo,
		SortBy: filter.SortBy, SortOrder: filter.SortOrder,
	})
}

func (q *listAdminQuery) GetOrderForAdmin(orderID uint) (*orderdomain.Order, error) {
	return q.svc.GetOrderForAdmin(orderID)
}

func (q *listAdminQuery) UpdateOrderStatus(orderID uint, status string) (*orderdomain.Order, error) {
	return q.svc.UpdateOrderStatus(orderID, status)
}

func (q *listAdminQuery) ExportOrderIDs(filter orderhttp.OrderListFilter, limit int) ([]uint, error) {
	return q.svc.ListOrderIDsForAdminExport(ordercontract.ListFilter{
		UserID: filter.UserID, UserKeyword: filter.UserKeyword, Status: filter.Status,
		OrderNo: filter.OrderNo, GuestEmail: filter.GuestEmail,
		ProductKeyword: filter.ProductKeyword, CreatedFrom: filter.CreatedFrom,
		CreatedTo: filter.CreatedTo, SortBy: filter.SortBy, SortOrder: filter.SortOrder,
	}, limit)
}

func (q *listAdminQuery) ExportOrdersByIDs(ids []uint) ([]orderdomain.Order, error) {
	return q.svc.ListOrdersForAdminExportByIDs(ids)
}

// listAdminResponse 是列表接口的响应骨架（只取断言需要的字段）。
type listAdminResponse struct {
	StatusCode int            `json:"status_code"`
	Data       []listAdminRow `json:"data"`
}

type listAdminRow struct {
	ID          uint             `json:"id"`
	Fulfillment *listFulfillment `json:"fulfillment"`
	Children    []listAdminRow   `json:"children"`
}

type listFulfillment struct {
	ID               uint   `json:"id"`
	Type             string `json:"type"`
	Status           string `json:"status"`
	Payload          string `json:"payload"`
	PayloadLineCount int    `json:"payload_line_count"`
}

// seedListOrderWithFulfillment 造一条带交付记录的订单（含子单形态），
// payload 是可识别的假卡密明文，逐行拼接。
func seedListOrderWithFulfillment(t *testing.T, fixture *realOrderStoreFixture, id uint, orderNo string, parentID *uint, secretLines int) {
	t.Helper()
	now := time.Now()
	order := orderdomain.Order{
		ID:          id,
		OrderNo:     orderNo,
		ParentID:    parentID,
		Status:      constants.OrderStatusDelivered,
		Currency:    "CNY",
		TotalAmount: money.FromDecimal(decimal.NewFromInt(100)),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := fixture.db.Create(&order).Error; err != nil {
		t.Fatalf("create order failed: %v", err)
	}
	lines := make([]string, 0, secretLines)
	for i := 0; i < secretLines; i++ {
		lines = append(lines, fmt.Sprintf("%s-%03d", listSecretMarker, i))
	}
	fulfillment := fulfillmentdomain.Fulfillment{
		ID:        id * 10,
		OrderID:   id,
		Type:      constants.FulfillmentTypeAuto,
		Status:    constants.FulfillmentStatusDelivered,
		Payload:   strings.Join(lines, "\n"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := fixture.db.Create(&fulfillment).Error; err != nil {
		t.Fatalf("create fulfillment failed: %v", err)
	}
}

// getAdminList 调后台订单列表接口，返回原始响应体与解析后的结构。
func getAdminList(t *testing.T, handler *orderhttp.AdminHandler) (*httptest.ResponseRecorder, listAdminResponse) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders?page=1&page_size=20", nil)
	handler.AdminListOrders(c)
	var parsed listAdminResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("parse list response failed: %v body=%s", err, recorder.Body.String())
	}
	return recorder, parsed
}

// TestAdminOrderListDoesNotLeakFulfillmentPlaintext 钉住「列表不回明文」：
// 后台订单列表一行一单，一页多单全量下发交付内容（卡密）明文，等于把多份卡密
// 一次性灌进浏览器内存与前端状态快照。列表页不展示交付内容（详情接口另走一条路），
// 因此列表口径是：有交付记录、payload 为空、payload_line_count 保留行数。
func TestAdminOrderListDoesNotLeakFulfillmentPlaintext(t *testing.T) {
	fixture := newRealOrderStoreFixture(t, "listredact")
	seedListOrderWithFulfillment(t, fixture, 8001, "LIST-PARENT-0001", nil, listParentSecretLines)
	parentID := uint(8001)
	seedListOrderWithFulfillment(t, fixture, 8002, "LIST-CHILD-0001", &parentID, listChildSecretLines)

	handler := newExportHandler(&listAdminQuery{svc: fixture.svc}, &exportUserDirectory{})
	recorder, parsed := getAdminList(t, handler)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), listSecretMarker) {
		t.Fatalf("admin order list leaked fulfillment plaintext:\n%s", recorder.Body.String())
	}
	if len(parsed.Data) != 1 {
		t.Fatalf("want 1 row got %d: %s", len(parsed.Data), recorder.Body.String())
	}
	row := parsed.Data[0]
	if row.Fulfillment == nil {
		t.Fatal("list row must keep the fulfillment record (列表页靠它判断是否已交付)")
	}
	if row.Fulfillment.Payload != "" {
		t.Fatalf("list row payload must be empty, got %q", row.Fulfillment.Payload)
	}
	if row.Fulfillment.PayloadLineCount != listParentSecretLines {
		t.Fatalf("parent payload_line_count want %d got %d", listParentSecretLines, row.Fulfillment.PayloadLineCount)
	}
	if len(row.Children) != 1 {
		t.Fatalf("want 1 child row got %d", len(row.Children))
	}
	child := row.Children[0]
	if child.Fulfillment == nil {
		t.Fatal("child row must keep the fulfillment record")
	}
	if child.Fulfillment.Payload != "" {
		t.Fatalf("child row payload must be empty, got %q", child.Fulfillment.Payload)
	}
	if child.Fulfillment.PayloadLineCount != listChildSecretLines {
		t.Fatalf("child payload_line_count want %d got %d", listChildSecretLines, child.Fulfillment.PayloadLineCount)
	}
}

// TestAdminOrderDetailKeepsTruncatedPayload 钉住「详情端本支未动」：
// 详情接口仍按原口径截断到 100 行返回明文（既有行为）。
// 收紧详情端是下一支的事；本支只保证列表不再下发明文，不顺手改详情的口径。
func TestAdminOrderDetailKeepsTruncatedPayload(t *testing.T) {
	fixture := newRealOrderStoreFixture(t, "listdetail")
	seedListOrderWithFulfillment(t, fixture, 8101, "LIST-DETAIL-0001", nil, listParentSecretLines)

	handler := newExportHandler(&listAdminQuery{svc: fixture.svc}, &exportUserDirectory{})
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders/8101", nil)
	c.Params = gin.Params{{Key: "id", Value: "8101"}}
	handler.AdminGetOrder(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", recorder.Code, recorder.Body.String())
	}
	var detail struct {
		Data struct {
			Fulfillment *listFulfillment `json:"fulfillment"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &detail); err != nil {
		t.Fatalf("parse detail response failed: %v body=%s", err, recorder.Body.String())
	}
	if detail.Data.Fulfillment == nil {
		t.Fatal("detail must keep fulfillment")
	}
	if detail.Data.Fulfillment.PayloadLineCount != listParentSecretLines {
		t.Fatalf("detail payload_line_count want %d got %d", listParentSecretLines, detail.Data.Fulfillment.PayloadLineCount)
	}
	if got := len(strings.Split(detail.Data.Fulfillment.Payload, "\n")); got != fulfillmentdomain.PayloadMaxPreviewLines {
		t.Fatalf("detail payload lines want %d got %d", fulfillmentdomain.PayloadMaxPreviewLines, got)
	}
}
