package transport_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/httpserver/middleware"
	"github.com/dujiao-next/internal/authz"
	auditlogapp "github.com/dujiao-next/internal/modules/auditlog/application"
	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	auditlogstore "github.com/dujiao-next/internal/modules/auditlog/infrastructure/gormstore"
	auditlogtransport "github.com/dujiao-next/internal/modules/auditlog/transport/http"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	admindomain "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminstore "github.com/dujiao-next/internal/modules/identity/admin/infrastructure/gormstore"
	adminauthapp "github.com/dujiao-next/internal/modules/identity/adminauth/application"
	"github.com/dujiao-next/internal/modules/identity/jwttoken"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// dataAccessE2ESecret 是本测试自用的 JWT 签名密钥，与被测代码无关。
const dataAccessE2ESecret = "auditlog-data-access-e2e-secret"

// TestAdminDataAccessAuditQuery 端到端验证敏感数据访问审计查询口：
//
//	a) 授权面：只有 system_admin（及走超管旁路的 is_super）可查，support / finance /
//	   readonly_auditor 三个未授权角色一律被 RBAC 拒绝（本仓默认拒绝：非超管匹配不到
//	   策略即 response.Forbidden）。仓库约定业务错误走 HTTP 200 + 信封内 status_code=403。
//	b) 只读检索：能按 operator / resource（order_no、resource_id）/ 时间区间过滤并分页。
//	c) 结构性不泄露明文：审计表只有访问事实列、无内容列，响应体不得出现任何 payload /
//	   detail 字段，也不得出现哨兵明文。
func TestAdminDataAccessAuditQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := newAuditlogE2EStore(t)

	authzService, err := authz.NewService(db)
	if err != nil {
		t.Fatalf("authz service: %v", err)
	}
	if err := authzService.BootstrapBuiltinRoles(); err != nil {
		t.Fatalf("bootstrap roles: %v", err)
	}

	adminRepo := adminstore.New(db)
	mkAdmin := func(username string, isSuper bool) *admindomain.Admin {
		a := &admindomain.Admin{Username: username, PasswordHash: "hash", IsSuper: isSuper}
		if err := adminRepo.Create(a); err != nil {
			t.Fatalf("create admin %s: %v", username, err)
		}
		return a
	}
	super := mkAdmin("e2e-root", true)
	systemAdmin := mkAdmin("e2e-sysadmin", false)
	support := mkAdmin("e2e-support", false)
	finance := mkAdmin("e2e-finance", false)
	auditor := mkAdmin("e2e-auditor", false)
	if err := authzService.SetAdminRoles(systemAdmin.ID, []string{"system_admin"}); err != nil {
		t.Fatalf("assign system_admin: %v", err)
	}
	if err := authzService.SetAdminRoles(support.ID, []string{"support"}); err != nil {
		t.Fatalf("assign support: %v", err)
	}
	if err := authzService.SetAdminRoles(finance.ID, []string{"finance"}); err != nil {
		t.Fatalf("assign finance: %v", err)
	}
	if err := authzService.SetAdminRoles(auditor.ID, []string{"readonly_auditor"}); err != nil {
		t.Fatalf("assign readonly_auditor: %v", err)
	}

	// 写入侧：直接落两条不同 operator / resource / 时间的审计行。
	//
	// 哨兵设计说明：审计表只存「访问事实」、不存内容，所以"页面不出现明文"必须用一条
	// 真存在于库里的敏感内容来证，而不是拿 resource_no 当明文（订单号本就属于可展示的
	// 元数据列）。这里往同库的 fulfillments 表塞一条 payload=哨兵明文的交付记录，审计行只
	// 用 resource_id 指向它；若查询口把审计表 join 成了第二个明文库，哨兵就会出现在响应里。
	const payloadSentinel = "CARD-PLAINTEXT-MUST-NOT-LEAK-9f3a"
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if err := db.Create(&fulfillmentdomain.Fulfillment{
		OrderID: 101,
		Type:    "auto",
		Status:  "delivered",
		Payload: payloadSentinel,
	}).Error; err != nil {
		t.Fatalf("seed fulfillment: %v", err)
	}
	seed := []*auditlogdomain.DataAccessLog{
		{ResourceType: auditlogdomain.DataAccessResourceFulfillment, ResourceID: 101, ResourceNo: "ORDER-A", OperatorAdminID: support.ID, OperatorUsername: "e2e-support", Action: auditlogdomain.DataAccessActionDownload, RecordCount: 3, RequestID: "req-a", CreatedAt: base},
		{ResourceType: auditlogdomain.DataAccessResourceFulfillment, ResourceID: 202, ResourceNo: "ORDER-B", OperatorAdminID: finance.ID, OperatorUsername: "e2e-finance", Action: auditlogdomain.DataAccessActionDownload, RecordCount: 7, RequestID: "req-b", CreatedAt: base.Add(2 * time.Hour)},
	}
	svc := auditlogapp.NewDataAccessService(auditlogstore.NewDataAccessStore(db))
	for _, row := range seed {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed audit row: %v", err)
		}
	}

	handler := auditlogtransport.NewAdminHandler(nil, nil, svc)
	router := gin.New()
	admin := router.Group("/api/v1/admin")
	admin.Use(middleware.JWTAuthMiddleware(dataAccessE2ESecret, adminRepo), middleware.AdminRBACMiddleware(authzService))
	auditlogtransport.RegisterAdminRoutes(admin, handler)

	query := func(admin *admindomain.Admin, rawQuery string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/data-access-logs?"+rawQuery, nil)
		req.Header.Set("Authorization", "Bearer "+signAuditlogAdminToken(t, admin))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// --- a) 授权面 ---
	// 未授权三角色均 403（默认拒绝语义）。
	for _, tc := range []struct {
		name  string
		admin *admindomain.Admin
	}{{"support", support}, {"finance", finance}, {"readonly_auditor", auditor}} {
		w := query(tc.admin, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"status_code":403`) {
			t.Fatalf("role %s must be denied (403): status=%d body=%q", tc.name, w.Code, w.Body.String())
		}
	}

	// system_admin 与超管可查，返回 200 且拿到两条。
	for _, tc := range []struct {
		name  string
		admin *admindomain.Admin
	}{{"system_admin", systemAdmin}, {"super", super}} {
		w := query(tc.admin, "")
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"status_code":403`) {
			t.Fatalf("%s must be allowed: status=%d body=%q", tc.name, w.Code, w.Body.String())
		}
		if got := decodeTotal(t, w); got != 2 {
			t.Fatalf("%s expected total=2, got %d body=%q", tc.name, got, w.Body.String())
		}
	}

	// --- b) 检索：operator_username / resource_no / resource_id / 时间 ---
	if total := decodeTotal(t, query(systemAdmin, "operator_username=e2e-support")); total != 1 {
		t.Fatalf("operator_username filter expected 1, got %d", total)
	}
	if total := decodeTotal(t, query(systemAdmin, "resource_id=202")); total != 1 {
		t.Fatalf("resource_id filter expected 1, got %d", total)
	}
	if total := decodeTotal(t, query(systemAdmin, "resource_no=ORDER-B")); total != 1 {
		t.Fatalf("resource_no filter expected 1, got %d", total)
	}
	// 时间区间：只要 base 之后 1 小时内的，应命中第 1 条而非第 2 条（+2h）。
	from := base.Add(-time.Minute).Format(time.RFC3339)
	to := base.Add(time.Hour).Format(time.RFC3339)
	if total := decodeTotal(t, query(systemAdmin, "created_from="+from+"&created_to="+to)); total != 1 {
		t.Fatalf("time-range filter expected 1, got %d", total)
	}
	// 非法分页/非法时间 → 400，不是空结果。
	if w := query(systemAdmin, "created_from=not-a-time"); !strings.Contains(w.Body.String(), `"status_code":400`) {
		t.Fatalf("bad time should be 400, got body=%q", w.Body.String())
	}

	// --- c) 分页 ---
	// page_size=1 时第一页只回 1 条、total 仍是 2、total_page=2。
	w := query(systemAdmin, "page_size=1&page=1")
	var pageResp struct {
		Data       []map[string]any `json:"data"`
		Pagination struct {
			Page      int   `json:"page"`
			PageSize  int   `json:"page_size"`
			Total     int64 `json:"total"`
			TotalPage int64 `json:"total_page"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pageResp); err != nil {
		t.Fatalf("decode page resp: %v body=%s", err, w.Body.String())
	}
	if len(pageResp.Data) != 1 || pageResp.Pagination.Total != 2 || pageResp.Pagination.TotalPage != 2 || pageResp.Pagination.Page != 1 {
		t.Fatalf("pagination wrong: len=%d total=%d total_page=%d page=%d body=%s",
			len(pageResp.Data), pageResp.Pagination.Total, pageResp.Pagination.TotalPage, pageResp.Pagination.Page, w.Body.String())
	}
	// 第 1 页（id DESC）应是后写入的 req-b，第 2 页是 req-a —— 证明 offset 生效、非全量返回。
	if got, _ := pageResp.Data[0]["request_id"].(string); got != "req-b" {
		t.Fatalf("page 1 expected req-b (id DESC), got %q", got)
	}
	if w2 := query(systemAdmin, "page_size=1&page=2"); firstRequestID(t, w2) != "req-a" {
		t.Fatalf("page 2 expected req-a, got %q", firstRequestID(t, w2))
	}

	// --- d) 结构性不泄露明文 ---
	// 哨兵明文只存在于 fulfillments.payload；审计口若把它 join / 透传出来，这里必红。
	full := query(systemAdmin, "").Body.String()
	if strings.Contains(full, payloadSentinel) {
		t.Fatalf("response leaked fulfillment payload plaintext: %q", full)
	}
	// 按 resource_id=101 精确取那条关联了哨兵交付的行，同样不得带出明文。
	if joined := query(systemAdmin, "resource_id=101").Body.String(); strings.Contains(joined, payloadSentinel) {
		t.Fatalf("resource_id filter pulled content from fulfillments: %q", joined)
	}
	for _, forbiddenKey := range []string{"payload", "detail", "secret", "delivery"} {
		if strings.Contains(strings.ToLower(full), `"`+forbiddenKey+`"`) {
			t.Fatalf("response contains forbidden content key %q: %q", forbiddenKey, full)
		}
	}
	// 每行只允许出现审计元数据列（client_ip 与 request_id 同属访问元数据，非内容列）。
	allowed := map[string]bool{
		"id": true, "resource_type": true, "resource_id": true, "resource_no": true,
		"operator_admin_id": true, "operator_username": true, "action": true,
		"record_count": true, "request_id": true, "client_ip": true, "created_at": true,
	}
	for _, row := range decodeRows(t, query(systemAdmin, "")) {
		for key := range row {
			if !allowed[key] {
				t.Fatalf("unexpected column %q in audit row: %v", key, row)
			}
		}
	}
}

func newAuditlogE2EStore(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:auditlog_data_access_%d?mode=memory&cache=shared", time.Now().UnixNano())),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&auditlogdomain.DataAccessLog{}, &admindomain.Admin{}, &fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func signAuditlogAdminToken(t *testing.T, admin *admindomain.Admin) string {
	t.Helper()
	now := time.Now()
	claims := adminauthapp.JWTClaims{
		AdminID:          admin.ID,
		Username:         admin.Username,
		TokenVersion:     admin.TokenVersion,
		Typ:              jwttoken.TypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)), IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now.Add(-time.Second))},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(dataAccessE2ESecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func decodeTotal(t *testing.T, w *httptest.ResponseRecorder) int64 {
	t.Helper()
	var resp struct {
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode total: %v body=%s", err, w.Body.String())
	}
	return resp.Pagination.Total
}

func decodeRows(t *testing.T, w *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	var resp struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode rows: %v body=%s", err, w.Body.String())
	}
	return resp.Data
}

func firstRequestID(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	rows := decodeRows(t, w)
	if len(rows) == 0 {
		return ""
	}
	got, _ := rows[0]["request_id"].(string)
	return got
}
