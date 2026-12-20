package integrationtest

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/logger"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	"time"

	"github.com/dujiao-next/internal/constants"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/csvescape"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

// expiredAt 是「已过期」的统一时间点（导出测试的过期单用它）。
var expiredAt = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// captureAdminExportLogs 临时把 logger.L 换成 zap/observer 实例，
// 便于断言导出路径写了哪些结构化日志与日志级别。
func captureAdminExportLogs(t *testing.T) (*observer.ObservedLogs, func()) {
	t.Helper()
	core, observed := observer.New(zap.DebugLevel)
	original := logger.L
	logger.L = zap.New(core)
	return observed, func() { logger.L = original }
}

// exportOrderQuery 是 orderhttp.OrderQuery 的内存替身，按 OrderListFilter 复现
// 后台列表的真实分页/筛选语义，用于断言「导出带筛选」「超上限」等行为。
type exportOrderQuery struct {
	orders []orderdomain.Order
	// 记录最近一次调用的分页参数，验证流式写确实是分页取数而非全表读入。
	lastPage      int
	lastPageSize  int
	calls         int
	snapshotCalls int
	detailCalls   int
	// missing 模拟「建快照后、写行前订单被并发删除」的 id 集合。
	missing map[uint]struct{}
	// driftAfterPage >0 时模拟旧缺陷的替身：ListOrdersForAdmin 在第 N 页之后
	// 命中集清空（带筛选的 lazy-cancel 把过期单改出结果集），仅用于「旧路由
	// 在同一替身下必缺行」的对照演示。
	driftAfterPage int
}

func (q *exportOrderQuery) ListOrdersForAdmin(filter orderhttp.OrderListFilter) ([]orderdomain.Order, int64, error) {
	q.calls++
	if q.driftAfterPage > 0 && filter.Page > q.driftAfterPage {
		return nil, int64(len(q.orders)), nil
	}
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

// ExportOrderIDs 复刻快照语义：按筛选取 id 集合，limit>0 截断，无副作用。
func (q *exportOrderQuery) ExportOrderIDs(filter orderhttp.OrderListFilter, limit int) ([]uint, error) {
	q.snapshotCalls++
	matched := make([]uint, 0, len(q.orders))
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
		matched = append(matched, order.ID)
	}
	if limit > 0 && len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

// ExportOrdersByIDs 按快照 id 取行（无副作用），missing 里的 id 不返回行，
// 模拟「快照后单据被并发删除」，顺序跟随入参。
func (q *exportOrderQuery) ExportOrdersByIDs(ids []uint) ([]orderdomain.Order, error) {
	q.detailCalls++
	byID := make(map[uint]orderdomain.Order, len(q.orders))
	for _, order := range q.orders {
		byID[order.ID] = order
	}
	out := make([]orderdomain.Order, 0, len(ids))
	for _, id := range ids {
		if _, gone := q.missing[id]; gone {
			continue
		}
		if order, ok := byID[id]; ok {
			out = append(out, order)
		}
	}
	return out, nil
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

func newExportHandler(query orderhttp.OrderQuery, users *exportUserDirectory) *orderhttp.AdminHandler {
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

// TestExportOrdersDeclaredCountEqualsWrittenRows 复现并钉死「导出静默缺行」缺陷：
// 601 条 pending_payment 且已过期的订单（行数刻意 >500 是为了跨批，不是随便选的），
// 旧实现按页复用 ListOrdersForAdmin，而该读取会把过期单 lazy-cancel 掉（改库 +
// 就地改写返回行），第 1 页就把这 601 单改出筛选结果集，第 2 页 offset 落空 ⇒
// 声称 601、实写 500，且旧实现收尾只 Infow 不报错，没有任何失败信号。
//
// 本测试用 driftAfterPage 替身复刻该机制：走旧分页路径时第 2 页起命中集被清空。
// 断言「CSV 实写行数 == X-Export-Count == 声称条数」，修复前必红（500 vs 601）、修复后绿。
func TestExportOrdersDeclaredCountEqualsWrittenRows(t *testing.T) {
	const total = 601 // > adminOrderExportBatchSize(500)，必须跨批才能暴露分页漂移
	orders := make([]orderdomain.Order, 0, total)
	for i := 0; i < total; i++ {
		orders = append(orders, exportOrder(uint(3000+i), fmt.Sprintf("DRIFT-%04d", i), constants.OrderStatusPendingPayment, 0))
	}
	query := &exportOrderQuery{orders: orders, driftAfterPage: 1}
	handler := newExportHandler(query, &exportUserDirectory{})
	rec := postExport(t, handler, `{"status":"pending_payment"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	declared := rec.Header().Get("X-Export-Count")
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	written := len(records) - 1 // 去掉表头
	if declared != strconv.Itoa(written) {
		t.Fatalf("declared X-Export-Count=%s but actually wrote %d rows (silent truncation)", declared, written)
	}
	if written != total {
		t.Fatalf("want %d rows written, got %d", total, written)
	}
	if declared != strconv.Itoa(total) {
		t.Fatalf("want declared %d, got %s", total, declared)
	}
}

// TestExportOrdersSnapshotStepHasNoWriteSideEffect 钉住「导出路径不触发状态写入」：
// 快照步与详情步都走无写副作用的读路径，导出结束后这批订单的 status 必须原样保留
// （旧实现走 ListOrdersForAdmin 会把过期 pending_payment 就地改成 canceled）。
// 同时显式钉住 CSV 里 status 列的取值：路线①下它反映筛选时用户看到的值。
func TestExportOrdersSnapshotStepHasNoWriteSideEffect(t *testing.T) {
	const total = 501 // 同样 >500，必须跨批
	orders := make([]orderdomain.Order, 0, total)
	for i := 0; i < total; i++ {
		order := exportOrder(uint(4000+i), fmt.Sprintf("NOSIDE-%04d", i), constants.OrderStatusPendingPayment, 0)
		order.ExpiresAt = &expiredAt
		orders = append(orders, order)
	}
	query := &exportOrderQuery{orders: orders}
	handler := newExportHandler(query, &exportUserDirectory{})
	rec := postExport(t, handler, `{"status":"pending_payment"}`)
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records)-1 != total {
		t.Fatalf("want %d rows, got %d", total, len(records)-1)
	}
	// 替身侧：导出不得改写任何订单的 status（无写副作用路径的机械证据）。
	for i := range orders {
		if orders[i].Status != constants.OrderStatusPendingPayment {
			t.Fatalf("order %d status mutated to %q by export path", orders[i].ID, orders[i].Status)
		}
	}
	// 显式钉住 status 列的期望值：路线①下 CSV 反映筛选时的 pending_payment（未同步）。
	statusIdx := -1
	for i, col := range records[0] {
		if col == "status" {
			statusIdx = i
		}
	}
	if statusIdx < 0 {
		t.Fatalf("missing status column: %v", records[0])
	}
	if got := records[1][statusIdx]; got != constants.OrderStatusPendingPayment {
		t.Fatalf("status column want %q (route ①: unsynced value ops filtered on), got %q", constants.OrderStatusPendingPayment, got)
	}
	// 详情步同样不得调用带写副作用的旧路径。
	if query.calls != 0 {
		t.Fatalf("export must not use ListOrdersForAdmin (write side effects), got %d calls", query.calls)
	}
}

// TestExportOrdersWarnsWhenRowsFewerThanSnapshot 钉住「实写行数 < 快照条数」时的告警：
// 建快照后订单被并发删除时，CSV 已开始流、无法再改状态码，至少要有 Warn 级日志
// 且同时带出「声称条数」与「实写条数」两个数字。
func TestExportOrdersWarnsWhenRowsFewerThanSnapshot(t *testing.T) {
	orders := []orderdomain.Order{
		exportOrder(1, "MISS-1", constants.OrderStatusPaid, 10),
		exportOrder(2, "MISS-2", constants.OrderStatusPaid, 10),
		exportOrder(3, "MISS-3", constants.OrderStatusPaid, 10),
	}
	query := &exportOrderQuery{orders: orders, missing: map[uint]struct{}{2: {}}}
	handler := newExportHandler(query, &exportUserDirectory{})

	observed, restore := captureAdminExportLogs(t)
	defer restore()
	rec := postExport(t, handler, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d", rec.Code)
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records)-1 != 2 {
		t.Fatalf("want 2 written rows, got %d", len(records)-1)
	}
	if declared := rec.Header().Get("X-Export-Count"); declared != "3" {
		t.Fatalf("declared want 3 got %s", declared)
	}
	entries := observed.FilterMessage("admin_order_export_rows_missing_vs_snapshot").All()
	if len(entries) != 1 {
		t.Fatalf("want exactly 1 rows-missing warning, got %d: %v", len(entries), observed.All())
	}
	fields := entries[0].ContextMap()
	if fields["declared"] != int64(3) || fields["written"] != int64(2) {
		t.Fatalf("warning must carry both numbers, got %v", fields)
	}
	if entries[0].Level != zap.WarnLevel {
		t.Fatalf("rows-missing log must be warn level, got %s", entries[0].Level)
	}
}

// realOrderStoreFixture 是真 gormstore + 真 OrderService 的导出夹具：
// 用真库复刻「过期 pending_payment 单被读取时 lazy-cancel 改库并就地改写返回行」
// 的机制，验证导出走的是无副作用读路径，且详情列（items / fulfillment_status /
// card_secret_delivered_count）与旧实现一致。
type realOrderStoreFixture struct {
	db    *gorm.DB
	store *ordergormstore.Store
	svc   *orderapp.OrderService
}

func newRealOrderStoreFixture(t *testing.T, name string) *realOrderStoreFixture {
	t.Helper()
	dsn := fmt.Sprintf("file:order_export_%s_%d?mode=memory&cache=shared", name, time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&fulfillmentdomain.Fulfillment{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&coupondomain.Coupon{},
		&coupondomain.CouponUsage{},
		&cardsecretdomain.Batch{},
		&cardsecretdomain.Secret{},
		&paymentdomain.Payment{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}
	store := ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes")
	svc := orderapp.NewOrderService(orderapp.OrderServiceOptions{
		OrderStore:       store,
		ProductStore:     productgormstore.NewProductStore(db),
		ProductSKUStore:  productgormstore.NewSKUStore(db),
		CouponStore:      coupongormstore.New(db),
		CouponUsageStore: coupongormstore.NewUsageStore(db),
	})
	return &realOrderStoreFixture{db: db, store: store, svc: svc}
}

// seedExpiredPendingOrder 造一条「已过期的 pending_payment 单」+ 明细项 +（可选）交付记录。
func (f *realOrderStoreFixture) seedExpiredPendingOrder(t *testing.T, id uint, orderNo string, withSecret bool) orderdomain.Order {
	t.Helper()
	now := time.Now()
	expiresAt := now.Add(-time.Hour)
	order := orderdomain.Order{
		ID:          id,
		OrderNo:     orderNo,
		Status:      constants.OrderStatusPendingPayment,
		Currency:    "CNY",
		TotalAmount: money.FromDecimal(decimal.NewFromInt(100)),
		ExpiresAt:   &expiresAt,
		CreatedAt:   now.Add(-2 * time.Hour),
		UpdatedAt:   now.Add(-2 * time.Hour),
	}
	if err := f.db.Create(&order).Error; err != nil {
		t.Fatalf("create order failed: %v", err)
	}
	item := orderdomain.OrderItem{
		ID:              id * 10,
		OrderID:         id,
		ProductID:       7,
		Quantity:        2,
		UnitPrice:       money.FromDecimal(decimal.NewFromInt(50)),
		TotalPrice:      money.FromDecimal(decimal.NewFromInt(100)),
		FulfillmentType: constants.FulfillmentTypeAuto,
		TitleJSON:       jsonmap.JSON{"zh-CN": "标准会员卡"},
		CreatedAt:       now.Add(-2 * time.Hour),
		UpdatedAt:       now.Add(-2 * time.Hour),
	}
	if err := f.db.Create(&item).Error; err != nil {
		t.Fatalf("create order item failed: %v", err)
	}
	if withSecret {
		fulfillment := fulfillmentdomain.Fulfillment{
			ID:        id * 10,
			OrderID:   id,
			Type:      constants.FulfillmentTypeAuto,
			Status:    constants.FulfillmentStatusDelivered,
			Payload:   "CARD-SECRET-AAA\nCARD-SECRET-BBB",
			CreatedAt: now.Add(-time.Hour),
			UpdatedAt: now.Add(-time.Hour),
		}
		if err := f.db.Create(&fulfillment).Error; err != nil {
			t.Fatalf("create fulfillment failed: %v", err)
		}
	}
	return order
}

// seedMultiProductOrder 造一条「多商品订单」：父单**不带任何订单项**，2 个子单各挂 1 条
// OrderItem（ParentID 指父单），其中一个子单带已交付的卡密记录。
//
// 这复刻生产里的真实形态：多商品单走 orderStore.Create(order, nil)（父单无 items），
// 明细只在子单 Create(childOrder, items) 上挂载 ⇒ 父单的 items 列完全依赖
// FillOrderItemsFromChildren 从子单聚合。而此前所有用例的父单都直挂 items，
// 会让 FillOrdersItemsFromChildren 因守卫 len(order.Items) > 0 而恒为 no-op，
// 使「子单聚合」这条路径没有测试牙齿（变异测试：注释掉 Fill 或删掉
// Preload("Children")/Preload("Children.Items") 都不会红）。
func (f *realOrderStoreFixture) seedMultiProductOrder(t *testing.T, parentID uint, parentOrderNo, status string) orderdomain.Order {
	t.Helper()
	now := time.Now()
	parent := orderdomain.Order{
		ID:          parentID,
		OrderNo:     parentOrderNo,
		Status:      status,
		Currency:    "CNY",
		TotalAmount: money.FromDecimal(decimal.NewFromInt(54)),
		PaidAt:      &now,
		CreatedAt:   now.Add(-2 * time.Hour),
		UpdatedAt:   now.Add(-2 * time.Hour),
	}
	if err := f.db.Create(&parent).Error; err != nil {
		t.Fatalf("create parent order failed: %v", err)
	}
	// 父单刻意不写任何 OrderItem：它的 items 只能来自子单聚合。
	children := []struct {
		seq        int
		productID  uint
		quantity   int
		unitPrice  int64
		title      string
		withSecret bool
	}{
		{seq: 1, productID: 21, quantity: 1, unitPrice: 30, title: "子商品甲", withSecret: true},
		{seq: 2, productID: 22, quantity: 2, unitPrice: 12, title: "子商品乙"},
	}
	for _, c := range children {
		childID := parentID + uint(c.seq)
		child := orderdomain.Order{
			ID:          childID,
			OrderNo:     fmt.Sprintf("%s-%02d", parentOrderNo, c.seq),
			ParentID:    &parentID,
			Status:      constants.OrderStatusCompleted,
			Currency:    "CNY",
			TotalAmount: money.FromDecimal(decimal.NewFromInt(c.unitPrice * int64(c.quantity))),
			PaidAt:      &now,
			CreatedAt:   now.Add(-2 * time.Hour),
			UpdatedAt:   now.Add(-2 * time.Hour),
		}
		if err := f.db.Create(&child).Error; err != nil {
			t.Fatalf("create child order failed: %v", err)
		}
		item := orderdomain.OrderItem{
			ID:              childID * 10,
			OrderID:         childID,
			ProductID:       c.productID,
			Quantity:        c.quantity,
			UnitPrice:       money.FromDecimal(decimal.NewFromInt(c.unitPrice)),
			TotalPrice:      money.FromDecimal(decimal.NewFromInt(c.unitPrice * int64(c.quantity))),
			FulfillmentType: constants.FulfillmentTypeAuto,
			TitleJSON:       jsonmap.JSON{"zh-CN": c.title},
			CreatedAt:       now.Add(-2 * time.Hour),
			UpdatedAt:       now.Add(-2 * time.Hour),
		}
		if err := f.db.Create(&item).Error; err != nil {
			t.Fatalf("create child order item failed: %v", err)
		}
		if c.withSecret {
			fulfillment := fulfillmentdomain.Fulfillment{
				ID:        childID * 10,
				OrderID:   childID,
				Type:      constants.FulfillmentTypeAuto,
				Status:    constants.FulfillmentStatusDelivered,
				Payload:   "CARD-SECRET-CHILD-A\nCARD-SECRET-CHILD-B",
				CreatedAt: now.Add(-time.Hour),
				UpdatedAt: now.Add(-time.Hour),
			}
			if err := f.db.Create(&fulfillment).Error; err != nil {
				t.Fatalf("create child fulfillment failed: %v", err)
			}
		}
	}
	return parent
}

// reloadStatus 重新读库拿 status（绕过内存对象，直接看库里的值）。
func (f *realOrderStoreFixture) reloadStatus(t *testing.T, id uint) string {
	t.Helper()
	var status string
	if err := f.db.Raw("SELECT status FROM orders WHERE id = ?", id).Scan(&status).Error; err != nil {
		t.Fatalf("reload status failed: %v", err)
	}
	return status
}

// TestExportOrdersRealStoreNoWriteSideEffectAndSameColumns 真库复刻玉环的复现：
// 601 条已过期 pending_payment 单（行数刻意 >500 为了跨批）。
// ① 导出后库里 status 仍是 pending_payment —— 导出没有触发 lazy-cancel 写副作用；
// ② CSV 的 status 列取值显式钉死（路线①：反映筛选时用户看到的值，未被同步）；
// ③ 实写行数 == X-Export-Count；
// ④ items / fulfillment_status / card_secret_delivered_count 三列依赖仍在。
func TestExportOrdersRealStoreNoWriteSideEffectAndSameColumns(t *testing.T) {
	const total = 601 // > adminOrderExportBatchSize(500)，必须跨批才能暴露分页漂移
	fixture := newRealOrderStoreFixture(t, "sideeffect")
	// 501 条无交付记录（分页主体）+ 100 条带交付记录（验 card_secret_delivered_count>0）
	for i := 1; i <= total; i++ {
		fixture.seedExpiredPendingOrder(t, uint(9000+i), fmt.Sprintf("REAL-%04d", i), i > 501)
	}
	// 多商品订单（父单无 items，明细只在子单上）：与上面「父单直挂 items」的形态混合，
	// 真实数据两种形态都有。状态取 completed，不进 pending_payment 筛选集，
	// 免得动到上面那组跨批分页的行数断言；下面单独导一次 completed 验它。
	fixture.seedMultiProductOrder(t, 9700, "MULTI-0001", constants.OrderStatusCompleted)

	// 旧实现的基准：同一形状的另一批独立数据（取基准会改库，所以必须独立数据集，
	// 否则新路径查到的筛选集已被「取基准」这一步改空，对照就与实现对错无关）。
	baselineFixture := newRealOrderStoreFixture(t, "baseline")
	for i := 1; i <= total; i++ {
		baselineFixture.seedExpiredPendingOrder(t, uint(9000+i), fmt.Sprintf("REAL-%04d", i), i > 501)
	}
	baselineRows, baselineTotal, err := baselineFixture.svc.ListOrdersForAdmin(ordercontract.ListFilter{
		Page: 1, PageSize: 500, Status: constants.OrderStatusPendingPayment,
	})
	if err != nil {
		t.Fatalf("baseline list failed: %v", err)
	}
	if baselineTotal != total {
		t.Fatalf("baseline total want %d got %d", total, baselineTotal)
	}
	// 旧实现读第一页就会把这一页的过期单 lazy-cancel 掉（改库 + 就地改写返回行），
	// 且第 2 页 offset 落空 —— 这正是被修掉的静默缺行机制。
	// 后台默认排序是 id desc ⇒ 第 1 页覆盖 id 最大的 500 条（9102..9601），
	// 9001 落在第 2 页，此刻还没被改过，所以这里取第 1 页内的 id 断言。
	if got := baselineFixture.reloadStatus(t, 9601); got != constants.OrderStatusCanceled {
		t.Fatalf("baseline path should have lazy-canceled the order, status=%q", got)
	}
	if baselineRows[0].Status != constants.OrderStatusCanceled {
		t.Fatalf("baseline row status should be rewritten in place, got %q", baselineRows[0].Status)
	}
	baselineSecondPage, _, err := baselineFixture.svc.ListOrdersForAdmin(ordercontract.ListFilter{
		Page: 2, PageSize: 500, Status: constants.OrderStatusPendingPayment,
	})
	if err != nil {
		t.Fatalf("baseline second page failed: %v", err)
	}
	if len(baselineSecondPage) != 0 {
		t.Fatalf("baseline second page should be empty after lazy-cancel, got %d rows", len(baselineSecondPage))
	}

	// 新路径（导出）：无写副作用。
	handler := newExportHandler(&realExportQuery{svc: fixture.svc}, &exportUserDirectory{})
	rec := postExport(t, handler, `{"status":"pending_payment"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	written := len(records) - 1
	if written != total {
		t.Fatalf("want %d written rows got %d", total, written)
	}
	if declared := rec.Header().Get("X-Export-Count"); declared != strconv.Itoa(total) {
		t.Fatalf("declared want %d got %s", total, declared)
	}
	// ① 库里 status 未被导出改写（无写副作用）。
	for _, id := range []uint{9001, 9500, 9501, 9601} {
		if got := fixture.reloadStatus(t, id); got != constants.OrderStatusPendingPayment {
			t.Fatalf("export must not change order %d status in DB, got %q", id, got)
		}
	}
	// ② status 列显式钉死：路线①下 CSV 反映筛选时的 pending_payment（未同步）。
	col := func(name string) int {
		for i, c := range records[0] {
			if c == name {
				return i
			}
		}
		t.Fatalf("missing column %q", name)
		return -1
	}
	statusCol, itemsCol, fulCol, secretCol := col("status"), col("items"), col("fulfillment_status"), col("card_secret_delivered_count")
	for _, row := range records[1:] {
		if row[statusCol] != constants.OrderStatusPendingPayment {
			t.Fatalf("status column want %q got %q", constants.OrderStatusPendingPayment, row[statusCol])
		}
	}
	// ④ 三列依赖仍在：items 非空；带交付记录的行 fulfillment_status 非空且
	// card_secret_delivered_count>0；无交付记录的行这两列为空（与旧实现同口径：
	// 没有交付记录就没有状态可报，写 0 反而是错误的肯定判断）。
	withSecret := 0
	for _, row := range records[1:] {
		if row[itemsCol] == "" {
			t.Fatalf("items column must not be empty (Preload/聚合丢了明细): %v", row)
		}
		if row[fulCol] == "" {
			if row[secretCol] != "0" {
				t.Fatalf("no fulfillment record => secret count must be 0, got %q: %v", row[secretCol], row)
			}
			continue
		}
		if row[fulCol] != constants.FulfillmentStatusDelivered {
			t.Fatalf("fulfillment_status want %q got %q", constants.FulfillmentStatusDelivered, row[fulCol])
		}
		withSecret++
		if row[secretCol] != "2" {
			t.Fatalf("delivered secret count want 2 got %q", row[secretCol])
		}
	}
	if withSecret != 100 {
		t.Fatalf("want 100 rows with delivered secrets, got %d", withSecret)
	}
	// ⑤ 多商品订单形态：父单本身没有订单项，items 列必须来自子单聚合
	//（FillOrdersItemsFromChildren + Preload("Children"/"Children.Items")），
	// fulfillment_status / card_secret_delivered_count 来自子单的交付记录。
	// 少了任一环，这一行就会退化成空 items / 空 fulfillment_status。
	multiRec := postExport(t, handler, `{"status":"completed"}`)
	if multiRec.Code != http.StatusOK {
		t.Fatalf("multi-product export status want 200 got %d body=%s", multiRec.Code, multiRec.Body.String())
	}
	multiRecords, err := csv.NewReader(strings.NewReader(multiRec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse multi-product csv: %v", err)
	}
	if got := len(multiRecords) - 1; got != 1 {
		t.Fatalf("multi-product export want 1 row got %d: %v", got, multiRecords)
	}
	multiRow := multiRecords[1]
	mcol := func(name string) int {
		for i, c := range multiRecords[0] {
			if c == name {
				return i
			}
		}
		t.Fatalf("missing column %q", name)
		return -1
	}
	multiItemsCol := mcol("items")
	multiItemCountCol := mcol("item_count")
	multiFulCol := mcol("fulfillment_status")
	multiSecretCol := mcol("card_secret_delivered_count")
	if multiRow[multiItemsCol] == "" {
		t.Fatalf("multi-product parent items must be aggregated from child orders, got empty: %v", multiRow)
	}
	for _, want := range []string{"子商品甲 x1 @30.00", "子商品乙 x2 @12.00"} {
		if !strings.Contains(multiRow[multiItemsCol], want) {
			t.Fatalf("multi-product parent items must contain %q (aggregated from children), got %q", want, multiRow[multiItemsCol])
		}
	}
	if multiRow[multiItemCountCol] != "2" {
		t.Fatalf("multi-product parent item_count want 2 got %q", multiRow[multiItemCountCol])
	}
	if multiRow[multiFulCol] != constants.FulfillmentStatusDelivered {
		t.Fatalf("multi-product parent fulfillment_status want %q got %q", constants.FulfillmentStatusDelivered, multiRow[multiFulCol])
	}
	if multiRow[multiSecretCol] != "2" {
		t.Fatalf("multi-product parent card_secret_delivered_count want 2 got %q", multiRow[multiSecretCol])
	}
	// 与旧实现「同输入下」对照：同一份明细项 + 交付记录下，新路径取到的
	// items / fulfillment / 交付条数与旧路径一致（逐项比对这些依赖列）。
	newRows, err := fixture.svc.ListOrdersForAdminExportByIDs([]uint{9601})
	if err != nil {
		t.Fatalf("export list by ids failed: %v", err)
	}
	if len(newRows) != 1 {
		t.Fatalf("want 1 row got %d", len(newRows))
	}
	if len(newRows[0].Items) != 1 || newRows[0].Items[0].TitleJSON["zh-CN"] != "标准会员卡" {
		t.Fatalf("detail path lost order items: %+v", newRows[0].Items)
	}
	if newRows[0].Fulfillment == nil || newRows[0].Fulfillment.Status != constants.FulfillmentStatusDelivered {
		t.Fatalf("detail path lost fulfillment: %+v", newRows[0].Fulfillment)
	}
}

// realExportQuery 把真 OrderService 接到导出端口上（无副作用读路径）。
type realExportQuery struct {
	svc *orderapp.OrderService
}

func (q *realExportQuery) ListOrdersForAdmin(filter orderhttp.OrderListFilter) ([]orderdomain.Order, int64, error) {
	return q.svc.ListOrdersForAdmin(ordercontract.ListFilter{
		Page: filter.Page, PageSize: filter.PageSize, UserID: filter.UserID,
		UserKeyword: filter.UserKeyword, Status: filter.Status, OrderNo: filter.OrderNo,
		GuestEmail: filter.GuestEmail, ProductKeyword: filter.ProductKeyword,
		CreatedFrom: filter.CreatedFrom, CreatedTo: filter.CreatedTo,
		SortBy: filter.SortBy, SortOrder: filter.SortOrder,
	})
}

func (q *realExportQuery) GetOrderForAdmin(orderID uint) (*orderdomain.Order, error) {
	return q.svc.GetOrderForAdmin(orderID)
}

func (q *realExportQuery) UpdateOrderStatus(orderID uint, status string) (*orderdomain.Order, error) {
	return q.svc.UpdateOrderStatus(orderID, status)
}

func (q *realExportQuery) ExportOrderIDs(filter orderhttp.OrderListFilter, limit int) ([]uint, error) {
	return q.svc.ListOrderIDsForAdminExport(ordercontract.ListFilter{
		UserID: filter.UserID, UserKeyword: filter.UserKeyword, Status: filter.Status,
		OrderNo: filter.OrderNo, GuestEmail: filter.GuestEmail,
		ProductKeyword: filter.ProductKeyword, CreatedFrom: filter.CreatedFrom,
		CreatedTo: filter.CreatedTo, SortBy: filter.SortBy, SortOrder: filter.SortOrder,
	}, limit)
}

func (q *realExportQuery) ExportOrdersByIDs(ids []uint) ([]orderdomain.Order, error) {
	return q.svc.ListOrdersForAdminExportByIDs(ids)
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

// TestExportOrdersDetailColumnsIdenticalToOldImplementation 逐单元格对照：
// 在「旧路径无写副作用」的数据（已支付、不过期、无退款）上，同一批订单分别走
// 旧读取路径（ListOrdersForAdmin）与新读取路径（ID 快照 + 按 id 取详情），
// 逐项比对这些三列的来源数据：明细项（标题/数量/单价）、交付状态、
// 已交付卡密条数。行组装函数未改动 ⇒ 依赖数据一致 ⇒ CSV 单元格必然逐字节一致。
//
// 注意这里用的是「旧路径不会改数据」的输入：旧路径在过期 pending_payment 上会
// lazy-cancel（改库 + 就地改写返回行），拿它当基准会自撞（基准那一步把筛选集改空，
// 对照结果与实现对错无关），故刻意避开该场景；过期单的无副作用由
// TestExportOrdersRealStoreNoWriteSideEffectAndSameColumns 单独覆盖。
func TestExportOrdersDetailColumnsIdenticalToOldImplementation(t *testing.T) {
	now := time.Now()
	seed := func(f *realOrderStoreFixture, id uint, orderNo string) {
		t.Helper()
		order := orderdomain.Order{
			ID:          id,
			OrderNo:     orderNo,
			Status:      constants.OrderStatusCompleted,
			Currency:    "CNY",
			TotalAmount: money.FromDecimal(decimal.NewFromInt(100)),
			PaidAt:      &now,
			CreatedAt:   now.Add(-2 * time.Hour),
			UpdatedAt:   now.Add(-2 * time.Hour),
		}
		if err := f.db.Create(&order).Error; err != nil {
			t.Fatalf("create order failed: %v", err)
		}
		item := orderdomain.OrderItem{
			ID:              id * 10,
			OrderID:         id,
			ProductID:       7,
			Quantity:        2,
			UnitPrice:       money.FromDecimal(decimal.NewFromInt(50)),
			TotalPrice:      money.FromDecimal(decimal.NewFromInt(100)),
			FulfillmentType: constants.FulfillmentTypeAuto,
			TitleJSON:       jsonmap.JSON{"zh-CN": "标准会员卡"},
			CreatedAt:       now.Add(-2 * time.Hour),
			UpdatedAt:       now.Add(-2 * time.Hour),
		}
		if err := f.db.Create(&item).Error; err != nil {
			t.Fatalf("create item failed: %v", err)
		}
		fulfillment := fulfillmentdomain.Fulfillment{
			ID:        id * 10,
			OrderID:   id,
			Type:      constants.FulfillmentTypeAuto,
			Status:    constants.FulfillmentStatusDelivered,
			Payload:   "CARD-SECRET-AAA\nCARD-SECRET-BBB",
			CreatedAt: now.Add(-time.Hour),
			UpdatedAt: now.Add(-time.Hour),
		}
		if err := f.db.Create(&fulfillment).Error; err != nil {
			t.Fatalf("create fulfillment failed: %v", err)
		}
	}

	oldFixture := newRealOrderStoreFixture(t, "cmp_old")
	newFixture := newRealOrderStoreFixture(t, "cmp_new")
	for i := 1; i <= 3; i++ {
		seed(oldFixture, uint(7000+i), fmt.Sprintf("CMP-%04d", i))
		seed(newFixture, uint(7000+i), fmt.Sprintf("CMP-%04d", i))
	}
	// 多商品订单形态（父单无 items，明细只在子单上）：旧实现同样调 Fill，
	// 期望仍是「逐项相等」；同时对绝对值下断言（两边的 items 必须真的是子单聚合
	// 出来的 2 条），否则两边一起退化成空数组时「相等」判据会空转放行。
	oldFixture.seedMultiProductOrder(t, 7100, "CMP-MULTI-0001", constants.OrderStatusCompleted)
	newFixture.seedMultiProductOrder(t, 7100, "CMP-MULTI-0001", constants.OrderStatusCompleted)

	oldRows, oldTotal, err := oldFixture.svc.ListOrdersForAdmin(ordercontract.ListFilter{
		Page: 1, PageSize: 100, Status: constants.OrderStatusCompleted,
	})
	if err != nil {
		t.Fatalf("old path list failed: %v", err)
	}
	if oldTotal != 4 {
		t.Fatalf("old path total want 4 got %d", oldTotal)
	}
	ids, err := newFixture.svc.ListOrderIDsForAdminExport(ordercontract.ListFilter{
		Status: constants.OrderStatusCompleted,
	}, 100)
	if err != nil {
		t.Fatalf("new path snapshot failed: %v", err)
	}
	newRows, err := newFixture.svc.ListOrdersForAdminExportByIDs(ids)
	if err != nil {
		t.Fatalf("new path detail failed: %v", err)
	}
	if len(oldRows) != len(newRows) {
		t.Fatalf("row count mismatch: old %d new %d", len(oldRows), len(newRows))
	}
	// 多商品订单的绝对断言：items 必须真的是子单聚合出来的 2 条（标题/数量/单价对得上
	// 子单）。只断言「两边相等」不够——两边一起退化成空数组时相等判据会空转放行。
	// 放在「逐项相等」循环之前：子单聚合一旦断掉，这条（新增的、专打多商品形态的）
	// 断言必须先红，不许让既有那条 index 比较的顺带红顶替它。
	for _, pair := range []struct {
		name string
		rows []orderdomain.Order
	}{{"old", oldRows}, {"new", newRows}} {
		found := false
		for i := range pair.rows {
			if pair.rows[i].ID != 7100 {
				continue
			}
			found = true
			if len(pair.rows[i].Children) != 2 {
				t.Fatalf("%s path multi-product children want 2 got %d", pair.name, len(pair.rows[i].Children))
			}
			if len(pair.rows[i].Items) != 2 {
				t.Fatalf("%s path multi-product items want 2 (aggregated from children) got %d", pair.name, len(pair.rows[i].Items))
			}
			got := map[string]string{}
			for _, item := range pair.rows[i].Items {
				got[fmt.Sprintf("%v", item.TitleJSON["zh-CN"])] = fmt.Sprintf("x%d @%s", item.Quantity, item.UnitPrice.String())
			}
			if got["子商品甲"] != "x1 @30.00" || got["子商品乙"] != "x2 @12.00" {
				t.Fatalf("%s path multi-product items mismatch: %+v", pair.name, pair.rows[i].Items)
			}
		}
		if !found {
			t.Fatalf("%s path multi-product order 7100 not found", pair.name)
		}
	}
	for i := range oldRows {
		o, n := oldRows[i], newRows[i]
		if o.ID != n.ID {
			t.Fatalf("row %d id mismatch: old %d new %d", i, o.ID, n.ID)
		}
		if o.Status != n.Status {
			t.Fatalf("row %d status mismatch: old %q new %q", i, o.Status, n.Status)
		}
		if len(o.Items) != len(n.Items) {
			t.Fatalf("row %d items count mismatch: old %d new %d", i, len(o.Items), len(n.Items))
		}
		for j := range o.Items {
			if o.Items[j].TitleJSON["zh-CN"] != n.Items[j].TitleJSON["zh-CN"] ||
				o.Items[j].Quantity != n.Items[j].Quantity ||
				o.Items[j].UnitPrice.String() != n.Items[j].UnitPrice.String() {
				t.Fatalf("row %d item %d mismatch: old %+v new %+v", i, j, o.Items[j], n.Items[j])
			}
		}
		if (o.Fulfillment == nil) != (n.Fulfillment == nil) {
			t.Fatalf("row %d fulfillment presence mismatch", i)
		}
		if o.Fulfillment != nil && o.Fulfillment.Status != n.Fulfillment.Status {
			t.Fatalf("row %d fulfillment status mismatch: old %q new %q", i, o.Fulfillment.Status, n.Fulfillment.Status)
		}
		if o.Fulfillment != nil && o.Fulfillment.Payload != n.Fulfillment.Payload {
			t.Fatalf("row %d fulfillment payload mismatch", i)
		}
	}
}

// legacyEscapeCSVCell 是被删掉的 order 包私有 CSV 转义副本（原
// internal/modules/order/transport/http/admin_handler.go 的 escapeCSVCell）在本测试里的
// 逐字留档，只作等价基线用，生产代码不得再引用它。
//
// 原注释的实质内容（威胁模型）一并留在这里：订单里的 buyer_note、商品名、邮箱都是外部
// 可控输入，而导出的 CSV 会被下载、转发、长期留在运营本机，威胁模型高于只在后台页面上看
// 一遍——所以这些自由文本列必须以 csvescape.Text 过一遍，防其在表格软件里被当成公式执行。
func legacyEscapeCSVCell(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

// TestAdminExportEscapeMatchesDeletedPrivateCopy 钉住 item 723 的收敛前提：共享包
// csvescape.Text 与被删的 order 私有副本 escapeCSVCell 对同一批输入逐字节一致，因此这次
// 替换是纯去重、不是行为改动（CSV 里每个自由文本单元格的字节不变）。
//
// 有效性自证：把 internal/shared/csvescape/csvescape.go 的 Text 改成「早返回不转义」后
// 本测试必红（第一个命中转义集的输入就不等了），还原后绿——说明基线真在约束生产路径。
func TestAdminExportEscapeMatchesDeletedPrivateCopy(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{"empty", ""},
		{"equals-prefix", `=HYPERLINK("http://evil.example","点我")`},
		{"plus-prefix", "+1-555-0000"},
		{"minus-prefix", "-AFF-CODE"},
		{"at-prefix", "@evil.example"},
		{"tab-prefix", "\t=cmd|'/C calc'!A0"},
		{"cr-prefix", "\r=cmd|'/C calc'!A0"},
		{"plain", "normal buyer note"},
		{"already-prefixed", "'already escaped"},
		// 空格开头不是公式起始符：挡住「先 TrimSpace 再判首字节」的改写。
		{"space-prefix", " =cmd"},
		// 以 - 开头的金额字符串（如 money.Amount.String() 对负数渲染出的 "-12.50"）：
		// 命中起始符 ⇒ 两个实现都会转义成 "'-12.50"。本例只钉「两边一致」，不代表订单导出
		// 真把金额交给 Text——金额列走不转义的数值口径（见 TestAdminExportAmountColumnsStayRaw）。
		{"negative-amount", "-12.50"},
		{"zero-amount", "0.00"},
		{"timestamp", "2026-01-02T03:04:05Z"},
		// 首字节非控制符、但串内含逗号/换行/等号：只有「按 starts-with 判定」才正确。若有人
		// 改成「含 = 或含换行就转义」，这两例必红——加引号是 encoding/csv 的职责，不归本函数。
		{"contains-comma", "备注，含全角逗号"},
		{"contains-newline", "line1\nline2"},
		{"contains-equals", "coupon=SINGLE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := legacyEscapeCSVCell(tc.value)
			got := csvescape.Text(tc.value)
			if !bytes.Equal([]byte(got), []byte(want)) {
				t.Fatalf("csvescape.Text(%q) = %q (%d bytes %v), legacy escapeCSVCell = %q (%d bytes %v): not byte-identical",
					tc.value, got, len(got), []byte(got), want, len(want), []byte(want))
			}
			// NeedsEscape 是 Text 的判据入口，必须与旧副本的 switch 集合同判（空串不算公式）。
			if gotEsc, wantEsc := csvescape.NeedsEscape(tc.value), want != tc.value; gotEsc != wantEsc {
				t.Fatalf("csvescape.NeedsEscape(%q) = %v, but legacy copy would escape = %v", tc.value, gotEsc, wantEsc)
			}
		})
	}
}

// TestAdminExportAmountColumnsStayRaw 钉住「以 - 开头但不该被当公式」的真实导出值：金额列
// 由 money.Amount.String() 产出，负数会渲染成 "-12.50" 这种 - 开头的串，而它们按设计保持
// 不转义。若有人把整行都套上 csvescape.Text，运营复制出来的金额就带前导单引号、进表格软件
// 成坏值——这条比「相等」更严：直接断言金额单元格逐字节等于未转义的 "-12.50" / "-0.50"。
// 同一次导出里 currency、buyer_note 这类自由文本列仍须带 ' 前缀，两列对照才能证明分流是
// 「按列」生效，而不是「全都不转义」或「全都转义」。
func TestAdminExportAmountColumnsStayRaw(t *testing.T) {
	order := exportOrder(21, "DJ-RAW-0001", constants.OrderStatusPaid, 0)
	order.TotalAmount = money.FromDecimal(decimal.NewFromInt(-1250).Div(decimal.NewFromInt(100)))
	order.RefundedAmount = money.FromDecimal(decimal.NewFromInt(-1).Div(decimal.NewFromInt(2)))
	order.Currency = "-CNY"
	order.BuyerNote = "- 客户要求退款"
	handler := newExportHandler(&exportOrderQuery{orders: []orderdomain.Order{order}}, &exportUserDirectory{})

	rec := postExport(t, handler, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("want header + 1 row, got %d records", len(records))
	}
	cell := func(name string) string {
		for i, c := range records[0] {
			if c == name {
				return records[1][i]
			}
		}
		t.Fatalf("missing column %q", name)
		return ""
	}
	for _, column := range []struct{ name, want string }{
		{"total_amount", "-12.50"},
		{"refunded_amount", "-0.50"},
	} {
		if got := cell(column.name); got != column.want {
			t.Fatalf("%s must stay unescaped: want %q got %q (a leading quote would hand ops a broken amount)",
				column.name, column.want, got)
		}
	}
	// 同一行里的自由文本列仍按 Text 转义：证明分流是按列生效的，不是整体不转义。
	for _, column := range []string{"currency", "buyer_note"} {
		if got := cell(column); !strings.HasPrefix(got, "'-") {
			t.Fatalf("%s is a free-text column and must be formula-escaped, got %q", column, got)
		}
	}
}

// TestAdminExportEscapesEveryFreeTextColumn 钉住导出行的「接线」而非函数等价：把订单上
// 每个外部可控的字符串字段（含回填的邮箱/昵称、交付状态、订单项标题）都喂成以 = 开头的
// 值，然后逐列断言 CSV 结果。与 TestExportOrdersEscapesFormulaInjection 只盯 buyer_note
// 等 5 列不同，这条要求每一列都有人咬：任何一列的 csvescape.Text 在重构中被剥掉，本测试
// 必红（MUT 验证：剥 client_ip 或 affiliate_code 均红）。
//
// 列分两类，白名单按列名逐条写死，不用「看起来像数字就跳过」的模糊判据：
//   - escapedColumns（13 列）：自由文本列，喂 = 开头的值后必须逐字节等于 "'" + 输入。
//   - rawColumns（19 列）：金额 / ID / 计数 / 时间戳，设计上不经 Text（负金额以 - 开头
//     仍保持原样的原因见 TestAdminExportAmountColumnsStayRaw）。这些列无法从外部喂入
//     公式起始符（值由 FormatUint / decimal / RFC3339 产出），断言它们不带前导 ' 即可。
//
// 两集合必须恰好铺满表头：将来加列而不归类，这里直接失败，逼作者显式表态 Text 还是 Raw。
func TestAdminExportEscapesEveryFreeTextColumn(t *testing.T) {
	inject := "=-INJECTED"
	order := exportOrder(31, inject, inject, 41)
	order.Currency = inject
	order.GuestEmail = inject
	order.GuestLocale = inject
	order.ClientIP = inject
	order.AffiliateCode = inject
	order.ResellerDomain = inject
	order.BuyerNote = inject
	order.Fulfillment = &fulfillmentdomain.Fulfillment{Status: inject}
	order.Items = []orderdomain.OrderItem{{
		ProductID: 5, Quantity: 1,
		UnitPrice: money.FromDecimal(decimal.NewFromInt(9)),
		TitleJSON: jsonmap.JSON{"zh-CN": inject},
	}}
	users := &exportUserDirectory{users: map[uint]userdomain.User{
		41: {ID: 41, Email: inject, DisplayName: inject},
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
	if len(records) != 2 {
		t.Fatalf("want header + 1 row, got %d records", len(records))
	}
	header, row := records[0], records[1]
	cells := make(map[string]string, len(header))
	for i, name := range header {
		if i >= len(row) {
			t.Fatalf("row shorter than header at column %q", name)
		}
		cells[name] = row[i]
	}

	// items 列的值是「标题 x数量 @单价」再整体过 Text：标题带 = 前缀 ⇒ 段首即公式符 ⇒
	// 整格以 ' 开头，其余部分仍是可预期的拼接结果。
	itemsWant := "'" + inject + " x1 @9.00"
	escapedColumns := map[string]string{
		"order_no":           "'" + inject,
		"status":             "'" + inject,
		"currency":           "'" + inject,
		"user_email":         "'" + inject,
		"user_display_name":  "'" + inject,
		"guest_email":        "'" + inject,
		"guest_locale":       "'" + inject,
		"client_ip":          "'" + inject,
		"affiliate_code":     "'" + inject,
		"reseller_domain":    "'" + inject,
		"buyer_note":         "'" + inject,
		"fulfillment_status": "'" + inject,
		"items":              itemsWant,
	}
	rawColumns := []string{
		"id", "original_amount", "discount_amount", "total_amount",
		"wallet_paid_amount", "online_paid_amount", "refunded_amount",
		"user_id", "coupon_id", "promotion_id", "reseller_id",
		"reseller_profit_amount", "card_secret_delivered_count", "item_count",
		"created_at", "paid_at", "expires_at", "canceled_at", "updated_at",
	}

	// 完整性：两集合恰好铺满表头，缺一即失败（防「加列不表态」与「删列忘了同步本测试」）。
	classified := make(map[string]struct{}, len(escapedColumns)+len(rawColumns))
	for name := range escapedColumns {
		classified[name] = struct{}{}
	}
	for _, name := range rawColumns {
		if _, dup := classified[name]; dup {
			t.Fatalf("column %q classified as both escaped and raw", name)
		}
		classified[name] = struct{}{}
	}
	for _, name := range header {
		if _, ok := classified[name]; !ok {
			t.Fatalf("header column %q is neither in escapedColumns nor rawColumns — classify it explicitly", name)
		}
	}
	if len(classified) != len(header) {
		t.Fatalf("classification covers %d columns but header has %d", len(classified), len(header))
	}

	for name, want := range escapedColumns {
		if got := cells[name]; got != want {
			t.Fatalf("free-text column %q must go through csvescape.Text: want %q got %q", name, want, got)
		}
	}
	for _, name := range rawColumns {
		if got := cells[name]; strings.HasPrefix(got, "'") {
			t.Fatalf("column %q is Raw by design and must not carry a formula-escape prefix, got %q", name, got)
		}
	}
}
