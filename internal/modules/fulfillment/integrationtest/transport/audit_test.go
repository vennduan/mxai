package transport_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/app/httpserver/middleware"
	"github.com/dujiao-next/internal/authz"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	fulfillmenttransport "github.com/dujiao-next/internal/modules/fulfillment/transport/http"
	admindomain "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminstore "github.com/dujiao-next/internal/modules/identity/admin/infrastructure/gormstore"
	adminauthapp "github.com/dujiao-next/internal/modules/identity/adminauth/application"
	"github.com/dujiao-next/internal/modules/identity/jwttoken"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	auditlogapp "github.com/dujiao-next/internal/modules/auditlog/application"
	auditlogcontract "github.com/dujiao-next/internal/modules/auditlog/contract"
	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	auditloggormstore "github.com/dujiao-next/internal/modules/auditlog/infrastructure/gormstore"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// knownSecretPlaintext 是写入交付内容、用来证明审计记录绝不含 payload 明文的哨兵串。
const knownSecretPlaintext = "CARD-PLAINTEXT-MUST-NOT-LEAK-9f3a"

type stubCreator struct{}

func (stubCreator) CreateManual(fulfillmenttransport.CreateManualInput) (*fulfillmentdomain.Fulfillment, error) {
	return &fulfillmentdomain.Fulfillment{}, nil
}

type stubOrderReader struct {
	order *orderdomain.Order
	err   error
}

func (s stubOrderReader) GetOrderForAdmin(uint) (*orderdomain.Order, error) { return s.order, s.err }

func newAuditRecorder(t *testing.T) (*gorm.DB, *auditlogapp.DataAccessService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:fulfill_audit_%d?mode=memory&cache=shared", time.Now().UnixNano())),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&auditlogdomain.DataAccessLog{}); err != nil {
		t.Fatalf("automigrate data_access_logs: %v", err)
	}
	return db, auditlogapp.NewDataAccessService(auditloggormstore.NewDataAccessStore(db))
}

// recorderAdapter 把 auditlog 服务适配成 fulfillment transport 端口的最小实现。
type recorderAdapter struct {
	svc *auditlogapp.DataAccessService
}

func (r recorderAdapter) RecordFulfillmentAccess(in fulfillmenttransport.FulfillmentAccessAudit) error {
	return r.svc.Record(auditlogapp.DataAccessRecord{
		ResourceType:     auditlogdomain.DataAccessResourceFulfillment,
		ResourceID:       in.OrderID,
		ResourceNo:       in.OrderNo,
		OperatorAdminID:  in.OperatorAdminID,
		OperatorUsername: in.OperatorUsername,
		Action:           auditlogdomain.DataAccessActionDownload,
		RecordCount:      in.RecordCount,
		RequestID:        in.RequestID,
		ClientIP:         in.ClientIP,
	})
}

func orderWithPayload(payload string) *orderdomain.Order {
	return &orderdomain.Order{
		ID:          4242,
		OrderNo:     "FUL-AUDIT-ORDER-001",
		Fulfillment: &fulfillmentdomain.Fulfillment{Payload: payload},
	}
}

type downloadCtx struct {
	c *gin.Context
	w *httptest.ResponseRecorder
}

func newDownloadRequest(orderID string, adminID uint, username, requestID string) downloadCtx {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders/"+orderID+"/fulfillment/download", nil)
	c.Params = gin.Params{{Key: "id", Value: orderID}}
	if adminID != 0 {
		c.Set("admin_id", adminID)
	}
	c.Set("username", username)
	c.Set("request_id", requestID)
	return downloadCtx{c: c, w: w}
}

// TestDownloadRecordsAuditFromDB 验收判据 1+2：成功下载后从库里读回那条记录，
// 断字段齐全（order_id / 行数 / operator / request_id），且记录文本不含卡密明文。
func TestDownloadRecordsAuditFromDB(t *testing.T) {
	db, svc := newAuditRecorder(t)
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload(knownSecretPlaintext + "\nsecond-line")}, recorderAdapter{svc: svc})

	dctx := newDownloadRequest("4242", 77, "alice", "req-abc")
	h.AdminDownloadFulfillment(dctx.c)

	if dctx.w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", dctx.w.Code)
	}
	if !strings.Contains(dctx.w.Body.String(), knownSecretPlaintext) {
		t.Fatalf("expected payload served to operator, body=%q", dctx.w.Body.String())
	}

	var rows []auditlogdomain.DataAccessLog
	if err := db.Find(&rows).Error; err != nil {
		t.Fatalf("read back audit: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 audit row, got %d", len(rows))
	}
	// 同时经 service 层读回一次，证明查询通道（决策 B 的读路径）能取到该记录。
	viaService, svcTotal, err := svc.List(auditlogcontract.DataAccessFilter{
		ResourceType:    auditlogdomain.DataAccessResourceFulfillment,
		OperatorAdminID: 77,
		RequestID:       "req-abc",
		Page:            1,
		PageSize:        10,
	})
	if err != nil {
		t.Fatalf("service list read-back: %v", err)
	}
	if svcTotal != 1 || len(viaService) != 1 {
		t.Fatalf("service read-back mismatch: total=%d len=%d", svcTotal, len(viaService))
	}
	row := rows[0]
	t.Logf("read-back audit row: id=%d order_id=%d order_no=%s record_count=%d operator_admin_id=%d operator_username=%s request_id=%s created_at=%s resource_type=%s action=%s",
		row.ID, row.ResourceID, row.ResourceNo, row.RecordCount, row.OperatorAdminID, row.OperatorUsername, row.RequestID, row.CreatedAt.Format(time.RFC3339), row.ResourceType, row.Action)
	if row.ResourceType != auditlogdomain.DataAccessResourceFulfillment || row.Action != auditlogdomain.DataAccessActionDownload {
		t.Fatalf("resource/action mismatch: %+v", row)
	}
	if row.ResourceID != 4242 {
		t.Fatalf("order_id mismatch: got %d want 4242", row.ResourceID)
	}
	if row.ResourceNo != "FUL-AUDIT-ORDER-001" {
		t.Fatalf("order_no mismatch: got %q", row.ResourceNo)
	}
	if row.RecordCount != 2 {
		t.Fatalf("record_count mismatch: got %d want 2", row.RecordCount)
	}
	if row.OperatorAdminID != 77 || row.OperatorUsername != "alice" {
		t.Fatalf("operator mismatch: %+v", row)
	}
	if row.RequestID != "req-abc" {
		t.Fatalf("request_id mismatch: got %q", row.RequestID)
	}
	if row.CreatedAt.IsZero() {
		t.Fatalf("created_at not set")
	}

	// 判据 2：整行序列化后不得含已知卡密明文（raw 行与 service 读回行都查）。
	blob := fmt.Sprintf("%+v|%s|%s|%d|%s", row, row.ResourceType, row.ResourceNo, row.RecordCount, row.RequestID)
	serviceBlob := fmt.Sprintf("%+v", viaService[0])
	if strings.Contains(blob, knownSecretPlaintext) || strings.Contains(serviceBlob, knownSecretPlaintext) {
		t.Fatalf("audit record leaked payload plaintext: raw=%q service=%q", blob, serviceBlob)
	}
	if len(viaService) != 0 && strings.Contains(serviceBlob, "second-line") {
		t.Fatalf("audit record leaked payload line: %q", serviceBlob)
	}
}

// TestDownloadRecordsClientIP 走现有 download 路径发起一次带已知来源的请求，断言落库
// 该行 client_ip 非空且与请求来源一致。取值口径与 AdminLoginLog 一致：handler 直接取
// gin 的 c.ClientIP()（全仓无自定义 XFF 解析，统一依赖 trusted_proxies 行为），本测试
// 只设 RemoteAddr 不设 X-Forwarded-For，故 gin 回落为 TCP 源地址。
func TestDownloadRecordsClientIP(t *testing.T) {
	db, svc := newAuditRecorder(t)
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload(knownSecretPlaintext)}, recorderAdapter{svc: svc})

	const sourceIP = "203.0.113.7"
	dctx := newDownloadRequest("4242", 77, "alice", "req-ip")
	dctx.c.Request.RemoteAddr = sourceIP + ":54321"
	h.AdminDownloadFulfillment(dctx.c)

	if dctx.w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d body=%q", dctx.w.Code, dctx.w.Body.String())
	}
	var rows []auditlogdomain.DataAccessLog
	if err := db.Find(&rows).Error; err != nil {
		t.Fatalf("read back audit: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 audit row, got %d", len(rows))
	}
	if rows[0].ClientIP == "" {
		t.Fatalf("client_ip must be recorded, got empty")
	}
	if rows[0].ClientIP != sourceIP {
		t.Fatalf("client_ip mismatch: got %q want %q", rows[0].ClientIP, sourceIP)
	}
}

// TestDownloadSuperAdminPathRecordsAudit 验收判据 3：超管这一路（不经 RBAC 判定，
// 由 handler 直接记录）同样落库——这是中间件方案会漏掉的那条路。
func TestDownloadSuperAdminPathRecordsAudit(t *testing.T) {
	db, svc := newAuditRecorder(t)
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload(knownSecretPlaintext)}, recorderAdapter{svc: svc})

	dctx := newDownloadRequest("4242", 1, "root", "req-super")
	dctx.c.Set("admin_is_super", true) // 超管标记：RBAC 中间件见此会 c.Next() 跳过判定
	h.AdminDownloadFulfillment(dctx.c)

	if dctx.w.Code != http.StatusOK {
		t.Fatalf("super download not served: status=%d", dctx.w.Code)
	}
	var count int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Where("operator_admin_id = ?", 1).Count(&count).Error; err != nil {
		t.Fatalf("count super audit: %v", err)
	}
	if count != 1 {
		t.Fatalf("super-admin download must still be audited, got %d rows", count)
	}
}

// TestDownloadEmptyPayloadWritesNoAudit 验收判据 4（空 payload 口径）：未向外部交付敏感内容时不写审计。
func TestDownloadEmptyPayloadWritesNoAudit(t *testing.T) {
	db, svc := newAuditRecorder(t)
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload("")}, recorderAdapter{svc: svc})

	dctx := newDownloadRequest("4242", 77, "alice", "req-empty")
	h.AdminDownloadFulfillment(dctx.c)

	var count int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Count(&count).Error; err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if count != 0 {
		t.Fatalf("empty payload must not write audit, got %d rows", count)
	}
}

// TestDownloadFailClosedWhenAuditFails 验收判据 4（失败口径）：审计写失败时拒绝下发，
// 响应体不含明文，且库中无残留行——证明 handler 是 fail-closed，不是「照发不记」。
func TestDownloadFailClosedWhenAuditFails(t *testing.T) {
	// 故意不建表，让 Create 报错，模拟审计落库失败。
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:fulfill_audit_fail_%d?mode=memory&cache=shared", time.Now().UnixNano())),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	svc := auditlogapp.NewDataAccessService(auditloggormstore.NewDataAccessStore(db))
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload(knownSecretPlaintext)}, recorderAdapter{svc: svc})

	dctx := newDownloadRequest("4242", 77, "alice", "req-fail")
	h.AdminDownloadFulfillment(dctx.c)

	if strings.Contains(dctx.w.Body.String(), knownSecretPlaintext) {
		t.Fatalf("fail-closed violated: payload served despite audit failure")
	}
	if !strings.Contains(dctx.w.Body.String(), "status_code") {
		t.Fatalf("expected error envelope when audit fails, body=%q", dctx.w.Body.String())
	}
	if countRows := func() int64 {
		var n int64
		_ = db.Table("data_access_logs").Count(&n).Error
		return n
	}(); countRows != 0 {
		t.Fatalf("no audit row should persist on failure path, got %d", countRows)
	}
}

// TestServiceListReadsBackWithoutPlaintext 决策 B 第 2 点：经 application/service 层读出下载记录，
// 断字段齐、序列化后无明文（本 PR 的查询能力交付到 service 层，HTTP 口待续）。
func TestServiceListReadsBackWithoutPlaintext(t *testing.T) {
	db, svc := newAuditRecorder(t)
	if err := db.AutoMigrate(&fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatalf("automigrate fulfillments: %v", err)
	}
	if err := svc.Record(auditlogapp.DataAccessRecord{
		ResourceType:     auditlogdomain.DataAccessResourceFulfillment,
		ResourceID:       900,
		ResourceNo:       "FUL-LIST-1",
		OperatorAdminID:  5,
		OperatorUsername: "carol",
		Action:           auditlogdomain.DataAccessActionDownload,
		RecordCount:      3,
		RequestID:        "req-list",
	}); err != nil {
		t.Fatalf("record: %v", err)
	}
	// 库中出现一条含明文的“交付内容”（另一张表），审计记录不得串入。
	if err := db.Create(&fulfillmentdomain.Fulfillment{OrderID: 900, Payload: knownSecretPlaintext}).Error; err != nil {
		t.Fatalf("seed fulfillment: %v", err)
	}

	rows, total, err := svc.List(auditlogcontract.DataAccessFilter{
		ResourceType:    auditlogdomain.DataAccessResourceFulfillment,
		OperatorAdminID: 5,
		Page:            1,
		PageSize:        10,
	})
	if err != nil {
		t.Fatalf("service list: %v", err)
	}
	if total != 1 || len(rows) != 1 {
		t.Fatalf("expected 1 row via service, got total=%d len=%d", total, len(rows))
	}
	row := rows[0]
	if row.ResourceID != 900 || row.RecordCount != 3 || row.RequestID != "req-list" || row.OperatorUsername != "carol" {
		t.Fatalf("field mismatch: %+v", row)
	}
	blob := fmt.Sprintf("%+v|%s|%s", row, row.ResourceNo, row.RequestID)
	if strings.Contains(blob, knownSecretPlaintext) {
		t.Fatalf("service read leaked payload plaintext: %q", blob)
	}
}

// TestSuperAdminRBACBypassPathStillAudited 约束 1 的端到端证明：
// 超管带 admin_is_super 时 AdminRBACMiddleware 直接 c.Next() 跳过一切策略判定
// （middleware.go:254-259），若把审计记在 RBAC 中间件里这条路径必然零记录。
// 本测试用真实 JWT + 真实 Casbin 中间件栈走 HTTP，断言：
//
//	a) 超管下载 200 且 data_access_logs 落库（中间件方案的漏记路径）；
//	b) 有 support 角色的普通管理员下载同样落库；
//	c) 无任何角色的管理员被 RBAC 403 拒绝，且不产生审计行（记录点在 handler、发生在授权之后）。
func TestSuperAdminRBACBypassPathStillAudited(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, svc := newAuditRecorder(t)
	if err := db.AutoMigrate(&admindomain.Admin{}); err != nil {
		t.Fatalf("automigrate admins: %v", err)
	}
	adminRepo := adminstore.New(db)
	super := &admindomain.Admin{Username: "e2e-root", PasswordHash: "hash", IsSuper: true}
	supportAdmin := &admindomain.Admin{Username: "e2e-support", PasswordHash: "hash"}
	noRole := &admindomain.Admin{Username: "e2e-norole", PasswordHash: "hash"}
	for _, a := range []*admindomain.Admin{super, supportAdmin, noRole} {
		if err := adminRepo.Create(a); err != nil {
			t.Fatalf("create admin %s: %v", a.Username, err)
		}
	}
	authzService, err := authz.NewService(db)
	if err != nil {
		t.Fatalf("authz service: %v", err)
	}
	if err := authzService.BootstrapBuiltinRoles(); err != nil {
		t.Fatalf("bootstrap roles: %v", err)
	}
	if err := authzService.SetAdminRoles(supportAdmin.ID, []string{"support"}); err != nil {
		t.Fatalf("assign support role: %v", err)
	}

	handler := fulfillmenttransport.NewAdminHandler(
		stubCreator{},
		stubOrderReader{order: orderWithPayload(knownSecretPlaintext)},
		recorderAdapter{svc: svc},
	)
	router := gin.New()
	admin := router.Group("/api/v1/admin")
	admin.Use(middleware.JWTAuthMiddleware(e2eJWTSecret, adminRepo), middleware.AdminRBACMiddleware(authzService))
	fulfillmenttransport.RegisterAdminRoutes(admin, handler)

	do := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/orders/4242/fulfillment/download", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	w := do(signE2EAdminToken(t, super))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), knownSecretPlaintext) {
		t.Fatalf("super admin download failed: status=%d body=%q", w.Code, w.Body.String())
	}
	var superRows int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Where("operator_admin_id = ?", super.ID).Count(&superRows).Error; err != nil {
		t.Fatalf("count super audit rows: %v", err)
	}
	if superRows != 1 {
		t.Fatalf("super-admin (RBAC-bypass) download must be audited, rows=%d", superRows)
	}

	w = do(signE2EAdminToken(t, supportAdmin))
	if w.Code != http.StatusOK {
		t.Fatalf("support download failed: status=%d", w.Code)
	}
	var supportRows int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Where("operator_admin_id = ?", supportAdmin.ID).Count(&supportRows).Error; err != nil {
		t.Fatalf("count support audit rows: %v", err)
	}
	if supportRows != 1 {
		t.Fatalf("support download must be audited, rows=%d", supportRows)
	}

	w = do(signE2EAdminToken(t, noRole))
	// 仓库约定：业务错误走 HTTP 200 + 信封内 status_code=403（response.Forbidden）。
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"status_code\":403") {
		t.Fatalf("role-less admin must be denied by RBAC, got %d body=%q", w.Code, w.Body.String())
	}
	var leaked int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Where("operator_admin_id = ?", noRole.ID).Count(&leaked).Error; err != nil {
		t.Fatalf("count denied audit rows: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("denied request must not produce audit rows, got %d", leaked)
	}
	var total int64
	if err := db.Model(&auditlogdomain.DataAccessLog{}).Count(&total).Error; err != nil {
		t.Fatalf("count all audit rows: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected exactly 2 audit rows total, got %d", total)
	}
}

const e2eJWTSecret = "fulfillment-audit-e2e-secret"

func signE2EAdminToken(t *testing.T, admin *admindomain.Admin) string {
	t.Helper()
	now := time.Now()
	claims := adminauthapp.JWTClaims{
		AdminID:      admin.ID,
		Username:     admin.Username,
		TokenVersion: admin.TokenVersion,
		Typ:          jwttoken.TypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Second)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(e2eJWTSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

// TestDownloadSucceedsWhenClientRequestIDExceedsColumnWidth 超长 X-Request-ID（客户端可控、
// RequestIDMiddleware 无长度上限）经 clamp 后不得触发 fail-closed：下载照常 200，库里
// request_id 收敛到 ≤64 rune。SQLite 不校验列宽，断言长度即可证 clamp 生效；报错只在
// Postgres 出现，不能让"测试绿"掩盖列宽溢出。fail-closed 本身不受影响（见
// TestDownloadFailClosedWhenAuditFails：store 真失败仍拒绝下发）。
func TestDownloadSucceedsWhenClientRequestIDExceedsColumnWidth(t *testing.T) {
	db, svc := newAuditRecorder(t)
	h := fulfillmenttransport.NewAdminHandler(stubCreator{}, stubOrderReader{order: orderWithPayload(knownSecretPlaintext)}, recorderAdapter{svc: svc})

	dctx := newDownloadRequest("4242", 77, "审计管理员名字特别长的中文用户名一二三四五六七八九十", "r-9f3a-"+strings.Repeat("x", 200))
	h.AdminDownloadFulfillment(dctx.c)

	if dctx.w.Code != http.StatusOK {
		t.Fatalf("oversized request id must not break download: status=%d body=%q", dctx.w.Code, dctx.w.Body.String())
	}
	var rows []auditlogdomain.DataAccessLog
	if err := db.Find(&rows).Error; err != nil {
		t.Fatalf("read back audit: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 audit row, got %d", len(rows))
	}
	row := rows[0]
	if n := utf8.RuneCountInString(row.RequestID); n > 64 {
		t.Fatalf("request_id exceeded varchar(64): rune_len=%d", n)
	}
	if n := utf8.RuneCountInString(row.OperatorUsername); n > 100 {
		t.Fatalf("operator_username exceeded varchar(100): rune_len=%d", n)
	}
	if !utf8.ValidString(row.OperatorUsername) {
		t.Fatalf("clamped username must stay valid UTF-8 (rune truncation): %q", row.OperatorUsername)
	}
	if !strings.HasPrefix("审计管理员名字特别长的中文用户名一二三四五六七八九十", row.OperatorUsername) {
		t.Fatalf("clamped username must be a rune prefix of input: %q", row.OperatorUsername)
	}
}
