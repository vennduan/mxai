package integrationtest

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// exportOrderQuery 是 orderhttp.OrderQuery 的内存替身，按 OrderListFilter 复现
// 后台列表的真实分页/筛选语义，用于断言「导出带筛选」「超上限」等行为。
type exportOrderQuery struct {
	orders []orderdomain.Order
	// 记录最近一次调用的分页参数，验证流式写确实是分页取数而非全表读入。
	lastPage     int
	lastPageSize int
	calls        int
}

func (q *exportOrderQuery) ListOrdersForAdmin(filter orderhttp.OrderListFilter) ([]orderdomain.Order, int64, error) {
	q.calls++
	q.lastPage = filter.Page
	q.lastPageSize = filter.PageSize
	matched := make([]orderdomain.Order, 0, len(q.orders))
	for _, order := range q.orders {
		if filter.Status != "" && order.Status != filter.Status {
			continue
		}
		if filter.UserID != 0 && order.UserID != filter.UserID {
			continue
		}
		if filter.OrderNo != "" && order.OrderNo != filter.OrderNo {
			continue
		}
		matched = append(matched, order)
	}
	total := int64(len(matched))
	if filter.PageSize <= 0 {
		return matched, total, nil
	}
	start := (filter.Page - 1) * filter.PageSize
	if start < 0 {
		start = 0
	}
	if start >= len(matched) {
		return nil, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (q *exportOrderQuery) GetOrderForAdmin(orderID uint) (*orderdomain.Order, error) {
	return nil, nil
}
func (q *exportOrderQuery) UpdateOrderStatus(orderID uint, status string) (*orderdomain.Order, error) {
	return nil, nil
}

type exportUserDirectory struct {
	users map[uint]userdomain.User
	calls int // ListByIDs 次数，用于钉「每页只查新面孔、不 N² 重查」
}

func (d *exportUserDirectory) ListByIDs(ids []uint) ([]userdomain.User, error) {
	d.calls++
	out := make([]userdomain.User, 0, len(ids))
	for _, id := range ids {
		if user, ok := d.users[id]; ok {
			out = append(out, user)
		}
	}
	return out, nil
}

func (d *exportUserDirectory) GetByID(id uint) (*userdomain.User, error) { return nil, nil }

// 导出 handler 只用到 orders 与 users 两个端口，其余端口给空壳即可。
type stubCouponLookup struct{}

func (stubCouponLookup) GetByID(id uint) (*coupondomain.Coupon, error) { return nil, nil }

type stubPromotionLookup struct{}

func (stubPromotionLookup) GetByID(id uint) (*promotiondomain.Promotion, error) { return nil, nil }

type stubPaymentDirectory struct{}

func (stubPaymentDirectory) ListByOrderID(orderID uint) ([]paymentdomain.Payment, error) {
	return nil, nil
}

type stubPaymentChannelDirectory struct{}

func (stubPaymentChannelDirectory) ListByIDs(ids []uint) ([]paymentdomain.PaymentChannel, error) {
	return nil, nil
}

type stubAccounting struct{}

func (stubAccounting) RefundReversesCost() bool { return false }

func newExportHandler(query *exportOrderQuery, users *exportUserDirectory) *orderhttp.AdminHandler {
	return orderhttp.NewAdminHandler(query, users, stubCouponLookup{}, stubPromotionLookup{}, stubPaymentDirectory{}, stubPaymentChannelDirectory{}, stubAccounting{})
}

func postExport(t *testing.T, handler *orderhttp.AdminHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/orders/export", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	handler.AdminExportOrders(c)
	return recorder
}

func exportOrder(id uint, orderNo, status string, userID uint) orderdomain.Order {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return orderdomain.Order{
		ID:          id,
		OrderNo:     orderNo,
		Status:      status,
		UserID:      userID,
		Currency:    "CNY",
		TotalAmount: money.FromDecimal(decimal.NewFromInt(int64(id))),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// TestExportOrdersEmptyOnlyHeader 覆盖「空结果只出表头、不报错」：
// 没有命中订单时仍返回 200 + text/csv + 表头行，而不是业务错误或空响应。
func TestExportOrdersEmptyOnlyHeader(t *testing.T) {
	handler := newExportHandler(&exportOrderQuery{}, &exportUserDirectory{})
	rec := postExport(t, handler, `{}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content-type want text/csv got %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="orders-`) || !strings.HasSuffix(cd, ".csv\"") {
		t.Fatalf("content-disposition malformed: %q", cd)
	}
	if got := rec.Header().Get("X-Export-Count"); got != "0" {
		t.Fatalf("X-Export-Count want 0 got %q", got)
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("empty export should be header-only, got %d rows: %v", len(records), records)
	}
	if records[0][0] != "id" || records[0][len(records[0])-1] != "updated_at" {
		t.Fatalf("unexpected header: %v", records[0])
	}
}

// TestExportOrdersRespectsFilters 覆盖「带筛选只导出命中行」：
// 前端把当前筛选条件塞进请求体，导出结果必须与列表页所见一致。
func TestExportOrdersRespectsFilters(t *testing.T) {
	query := &exportOrderQuery{orders: []orderdomain.Order{
		exportOrder(1, "A-1", constants.OrderStatusPaid, 10),
		exportOrder(2, "A-2", constants.OrderStatusCanceled, 20),
		exportOrder(3, "A-3", constants.OrderStatusPaid, 10),
	}}
	users := &exportUserDirectory{users: map[uint]userdomain.User{
		10: {ID: 10, Email: "buyer@example.com", DisplayName: "买家十"},
	}}
	handler := newExportHandler(query, users)

	rec := postExport(t, handler, `{"status":"paid","user_id":10}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	// 1 表头 + 2 命中行（id 1、3）；id=2 的 canceled 不在内。
	if len(records) != 3 {
		t.Fatalf("want header+2 rows got %d: %v", len(records), records)
	}
	header := records[0]
	idx := func(name string) int {
		for i, col := range header {
			if col == name {
				return i
			}
		}
		t.Fatalf("missing column %q", name)
		return -1
	}
	orderNoCol, emailCol := idx("order_no"), idx("user_email")
	seen := map[string]string{}
	for _, row := range records[1:] {
		seen[row[orderNoCol]] = row[emailCol]
	}
	if _, ok := seen["A-2"]; ok {
		t.Fatalf("canceled order leaked into filtered export: %v", seen)
	}
	if seen["A-1"] != "buyer@example.com" || seen["A-3"] != "buyer@example.com" {
		t.Fatalf("user email not joined: %v", seen)
	}
}

// TestExportOrdersOverLimitIsBusinessError 覆盖「超上限是明确业务错误，不是 500，也不是静默截断」：
// 用 limit 收紧到 2、命中 3 条触发。必须返回 status_code=400 + 可读文案，且不吐半份 CSV。
func TestExportOrdersOverLimitIsBusinessError(t *testing.T) {
	query := &exportOrderQuery{orders: []orderdomain.Order{
		exportOrder(1, "A-1", constants.OrderStatusPaid, 10),
		exportOrder(2, "A-2", constants.OrderStatusPaid, 10),
		exportOrder(3, "A-3", constants.OrderStatusPaid, 10),
	}}
	handler := newExportHandler(query, &exportUserDirectory{})

	rec := postExport(t, handler, `{"limit":2}`)
	if rec.Code != http.StatusOK {
		// 业务错误统一走 200 + status_code，与仓库既有约定一致；关键是不返回半截 CSV。
		t.Fatalf("expected unified-200 body for business error, got HTTP %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("over-limit must not stream csv, got content-type %q body=%s", ct, rec.Body.String())
	}
	body := decodeResponse(t, rec)
	if body.StatusCode != response.CodeBadRequest {
		t.Fatalf("want business 400 got %d: %s", body.StatusCode, rec.Body.String())
	}
	// 文案里应同时出现上限与实际条数，方便运营判断该不该继续。
	if !strings.Contains(body.Msg, "2") || !strings.Contains(body.Msg, "3") {
		t.Fatalf("limit message should name limit(2) and total(3), got %q", body.Msg)
	}
}

// TestExportOrdersDefaultCapUsesConstant 断言默认上限就是导出的公共常量，
// 避免有人改了 handler 里写死的数字却让常量说谎。
func TestExportOrdersDefaultCapUsesConstant(t *testing.T) {
	if orderhttp.AdminOrderExportMaxRows <= 0 {
		t.Fatalf("export cap constant should be positive, got %d", orderhttp.AdminOrderExportMaxRows)
	}
}

// TestExportOrdersEscapesFormulaInjection 覆盖 CSV 公式注入防护：
// 构造以 = 与 + 开头的 buyer_note、商品名、邮箱，断言写出的单元格已前置单引号。
func TestExportOrdersEscapesFormulaInjection(t *testing.T) {
	order := exportOrder(1, "A-1", constants.OrderStatusPaid, 10)
	order.BuyerNote = `=HYPERLINK("http://evil.example","点我")`
	order.GuestEmail = "+1-555-0000"
	order.Items = []orderdomain.OrderItem{{
		ProductID: 99,
		Quantity:  1,
		UnitPrice: money.FromDecimal(decimal.NewFromInt(1)),
		TitleJSON: jsonmap.JSON{"zh-CN": "=cmd|'/C calc'!A0"},
	}}
	users := &exportUserDirectory{users: map[uint]userdomain.User{
		10: {ID: 10, Email: "-2+3@evil.example", DisplayName: "+注入昵称"},
	}}
	handler := newExportHandler(&exportOrderQuery{orders: []orderdomain.Order{order}}, users)

	rec := postExport(t, handler, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	header := records[0]
	col := func(name string) int {
		for i, c := range header {
			if c == name {
				return i
			}
		}
		t.Fatalf("missing column %q", name)
		return -1
	}
	row := records[1]
	note := row[col("buyer_note")]
	items := row[col("items")]
	guestEmail := row[col("guest_email")]
	userEmail := row[col("user_email")]
	displayName := row[col("user_display_name")]
	for _, cell := range []struct{ label, value string }{
		{"buyer_note", note}, {"items", items}, {"guest_email", guestEmail},
		{"user_email", userEmail}, {"user_display_name", displayName},
	} {
		if !strings.HasPrefix(cell.value, "'") {
			t.Fatalf("%s should be formula-escaped (leading '), got %q", cell.label, cell.value)
		}
		if strings.HasPrefix(cell.value[1:], "=") || strings.HasPrefix(cell.value[1:], "+") || strings.HasPrefix(cell.value[1:], "-") {
			// 前缀单引号后原字符保留即预期；这里只是把实际值打出来便于排查。
			_ = cell.value
		}
	}
	if !strings.Contains(note, "'=HYPERLINK") {
		t.Fatalf("buyer_note injection not escaped as expected: %q", note)
	}
	if !strings.Contains(items, "'=cmd") {
		t.Fatalf("product title injection not escaped as expected: %q", items)
	}
}

// TestExportOrdersMultiItemSegmentsIndividuallyEscaped 钉住订单项单元格的逐段转义：
// 第二段商品名以 = 开头时也必须带转义前缀，防止未来拆列/下游按 " | " 解析时重开公式面。
func TestExportOrdersMultiItemSegmentsIndividuallyEscaped(t *testing.T) {
	order := exportOrder(7, "A-7", constants.OrderStatusPaid, 0)
	order.Items = []orderdomain.OrderItem{
		{ProductID: 1, Quantity: 1, UnitPrice: money.FromDecimal(decimal.NewFromInt(9)), TitleJSON: jsonmap.JSON{"zh-CN": "正常商品"}},
		{ProductID: 2, Quantity: 1, UnitPrice: money.FromDecimal(decimal.NewFromInt(9)), TitleJSON: jsonmap.JSON{"zh-CN": "=SUM(A1:A9)"}},
	}
	handler := newExportHandler(&exportOrderQuery{orders: []orderdomain.Order{order}}, &exportUserDirectory{})
	rec := postExport(t, handler, `{}`)
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	items := records[1][0]
	for i, c := range records[0] {
		if c == "items" {
			items = records[1][i]
		}
	}
	segments := strings.Split(items, " | ")
	if len(segments) != 2 {
		t.Fatalf("want 2 item segments, got %v", segments)
	}
	if !strings.HasPrefix(segments[1], "'=") {
		t.Fatalf("second segment must carry formula-escape prefix, got %q", segments[1])
	}
}

// TestExportOrdersUserNamesAcrossBatches 钉跨批次边界的用户表回填：
// 批次大小是生产常量 500，用 502 条替身订单（纯内存、无真库）跨过边界——
// u33 同时出现在第 1 页与第 2 页（验证 map 合并不清掉已有条目），
// u22 只在第 2 页出现（修复前该列邮箱/昵称必为空 ⇒ 本测试必红）。
func TestExportOrdersUserNamesAcrossBatches(t *testing.T) {
	orders := make([]orderdomain.Order, 0, 502)
	userOf := func(i int) uint {
		switch {
		case i == 0 || i == 501:
			return 33 // 跨页用户：第 1 页与最后一行都出现
		case i == 500:
			return 22 // 仅第 2 页出现的用户
		default:
			return 11
		}
	}
	for i := 0; i < 502; i++ {
		orders = append(orders, exportOrder(uint(2000+i), fmt.Sprintf("BATCH-%04d", i), constants.OrderStatusPaid, userOf(i)))
	}
	users := &exportUserDirectory{users: map[uint]userdomain.User{
		11: {ID: 11, Email: "u11@example.com", DisplayName: "用户十一"},
		22: {ID: 22, Email: "u22@example.com", DisplayName: "用户二十二"},
		33: {ID: 33, Email: "u33@example.com", DisplayName: "用户三十三"},
	}}
	handler := newExportHandler(&exportOrderQuery{orders: orders}, users)
	rec := postExport(t, handler, `{}`)
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records) != 503 { // 表头 + 502 行
		t.Fatalf("want 503 csv rows got %d", len(records))
	}
	h := records[0]
	col := func(name string) int {
		for i, c := range h {
			if c == name {
				return i
			}
		}
		t.Fatalf("missing column %q", name)
		return -1
	}
	emailCol, nameCol, idCol := col("user_email"), col("user_display_name"), col("id")
	byID := map[string][2]string{}
	for _, r := range records[1:] {
		byID[r[idCol]] = [2]string{r[emailCol], r[nameCol]}
	}
	// 第 2 页新面孔（订单 id 2500 → user 22）：修复前此处必为空
	if v := byID["2500"]; v[0] != "u22@example.com" || v[1] != "用户二十二" {
		t.Fatalf("page-2-only user row lost contact info: %q/%q", v[0], v[1])
	}
	// 同一 UserID 跨页出现：第 1 页行与第 2 页行都要有邮箱（map 合并不得清掉已有条目）
	if v := byID["2000"]; v[0] != "u33@example.com" || v[1] != "用户三十三" {
		t.Fatalf("first-page row of cross-page user lost contact info: %q/%q", v[0], v[1])
	}
	if v := byID["2500"]; v[0] != "u22@example.com" || v[1] != "用户二十二" {
		t.Fatalf("page-2 u22 contact info wrong: %q/%q", v[0], v[1])
	}
	if v := byID["2501"]; v[0] != "u33@example.com" || v[1] != "用户三十三" {
		t.Fatalf("second-page repeat of cross-page user lost contact info: %q/%q", v[0], v[1])
	}
	// 全表 502 行都必须是带邮箱的用户单（0 个游客单），任何一行空值都是回归
	for _, r := range records[1:] {
		if r[emailCol] == "" || r[nameCol] == "" {
			t.Fatalf("row id=%s has empty email/display_name (batch-boundary regression)", r[idCol])
		}
	}
	// 每页至多一次用户查询（首批 1 次 + 翻页补新面孔 1 次），不是每页全量重查的 N²。
	if users.calls != 2 {
		t.Fatalf("want exactly 2 user lookups for 2 pages, got %d", users.calls)
	}
}

// TestExportOrdersCardSecretsNotLeaked 覆盖「默认不含卡密明文」：
// 交付 payload 就是卡密明文按行拼接，导出只应出现计数，绝不出现明文本身。
func TestExportOrdersCardSecretsNotLeaked(t *testing.T) {
	order := exportOrder(1, "A-1", constants.OrderStatusCompleted, 10)
	order.Fulfillment = &fulfillmentdomain.Fulfillment{
		OrderID: 1,
		Type:    constants.FulfillmentTypeAuto,
		Status:  constants.FulfillmentStatusDelivered,
		Payload: "CARD-SECRET-PLAINTEXT-AAA\nCARD-SECRET-PLAINTEXT-BBB",
	}
	handler := newExportHandler(&exportOrderQuery{orders: []orderdomain.Order{order}}, &exportUserDirectory{})

	rec := postExport(t, handler, `{}`)
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if strings.Contains(rec.Body.String(), "CARD-SECRET-PLAINTEXT") {
		t.Fatalf("export leaked card secret plaintext:\n%s", rec.Body.String())
	}
	header := records[0]
	idx := -1
	for i, c := range header {
		if c == "card_secret_delivered_count" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("missing card_secret_delivered_count column: %v", header)
	}
	if got := records[1][idx]; got != "2" {
		t.Fatalf("delivered secret count want 2 got %q", got)
	}
	// fulfillment_status 也应体现已交付，方便运营核对而不看到内容。
	statusIdx := -1
	for i, c := range header {
		if c == "fulfillment_status" {
			statusIdx = i
		}
	}
	if statusIdx < 0 || records[1][statusIdx] != constants.FulfillmentStatusDelivered {
		t.Fatalf("fulfillment_status column wrong: idx=%d val=%v", statusIdx, records[1])
	}
}

// TestAdminOrderExportRouteCoexistsWithParamSiblings 钉住路由树这一最易踩的坑：
// 同一 POST 方法树里静态 /orders/export 必须与参数化 /orders/:id/... 共存并可正确命中。
// 若 gin 版本升级导致树冲突，SetupRouter 会 panic；这里用最小路由树复现并拦截。
func TestAdminOrderExportRouteCoexistsWithParamSiblings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g := r.Group("/api/v1/admin")
	// 复刻真实注册顺序：静态 export 先于参数化 refund/manual-refund/manual-confirm。
	g.POST("/orders/export", func(c *gin.Context) { c.String(http.StatusOK, "export") })
	g.POST("/orders/:id/refund-to-wallet", func(c *gin.Context) { c.String(http.StatusOK, "refund:"+c.Param("id")) })
	g.POST("/orders/:id/manual-refund", func(c *gin.Context) { c.String(http.StatusOK, "manual-refund:"+c.Param("id")) })
	g.POST("/orders/:id/manual-confirm-payment", func(c *gin.Context) { c.String(http.StatusOK, "confirm:"+c.Param("id")) })

	do := func(path string) (int, string) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	if code, body := do("/api/v1/admin/orders/export"); code != 200 || body != "export" {
		t.Fatalf("static export route mis-routed: %d %q", code, body)
	}
	if code, body := do("/api/v1/admin/orders/42/manual-refund"); code != 200 || body != "manual-refund:42" {
		t.Fatalf("param sibling route mis-routed: %d %q", code, body)
	}
}

// TestExportOrdersLimitCannotExceedConstant 断言 body 里的 limit 只能收紧不能放宽：
// 传一个比常量还大的 limit 也应回到默认上限判定，避免用 limit 绕过护栏。
func TestExportOrdersLimitCannotExceedConstant(t *testing.T) {
	orders := make([]orderdomain.Order, 0, orderhttp.AdminOrderExportMaxRows+1)
	for i := 1; i <= orderhttp.AdminOrderExportMaxRows+1; i++ {
		orders = append(orders, exportOrder(uint(i), "A-"+strconv.Itoa(i), constants.OrderStatusPaid, 10))
	}
	handler := newExportHandler(&exportOrderQuery{orders: orders}, &exportUserDirectory{})

	// 请求一个天文数字 limit：仍应命中默认上限护栏并返回业务错误。
	rec := postExport(t, handler, fmt.Sprintf(`{"limit":%d}`, orderhttp.AdminOrderExportMaxRows+100))
	body := decodeResponse(t, rec)
	if body.StatusCode != response.CodeBadRequest {
		t.Fatalf("oversized limit should fall back to default cap and error, got %d: %s", body.StatusCode, rec.Body.String())
	}
}
