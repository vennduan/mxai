package application

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/auditlog/contract"
	"github.com/dujiao-next/internal/modules/auditlog/domain"
)

type userLoginRepositoryStub struct {
	created *domain.UserLoginLog
}

func (s *userLoginRepositoryStub) Create(item *domain.UserLoginLog) error {
	s.created = item
	return nil
}

func (s *userLoginRepositoryStub) ListAdmin(contract.UserLoginFilter) ([]domain.UserLoginLog, int64, error) {
	return nil, 0, nil
}

func (s *userLoginRepositoryStub) ListByUser(uint, int, int) ([]domain.UserLoginLog, int64, error) {
	return nil, 0, nil
}

type authzRepositoryStub struct {
	created *domain.AuthzAuditLog
}

func (s *authzRepositoryStub) Create(item *domain.AuthzAuditLog) error {
	s.created = item
	return nil
}

func (s *authzRepositoryStub) ListAdmin(contract.AuthzFilter) ([]domain.AuthzAuditLog, int64, error) {
	return nil, 0, nil
}

func TestUserLoginServiceRecordPreservesNormalizationContract(t *testing.T) {
	repo := &userLoginRepositoryStub{}
	service := NewUserLoginService(repo)

	err := service.Record(UserLoginRecord{
		UserID:      42,
		Email:       " Alice@Example.COM ",
		Status:      "unexpected",
		ClientIP:    " 127.0.0.1 ",
		UserAgent:   " test-agent ",
		LoginSource: "",
		RequestID:   " request-1 ",
	})
	if err != nil {
		t.Fatalf("record login: %v", err)
	}
	if repo.created == nil {
		t.Fatal("expected login log to be created")
	}
	if repo.created.Email != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", repo.created.Email)
	}
	if repo.created.Status != constants.LoginLogStatusFailed {
		t.Fatalf("expected failed status, got %q", repo.created.Status)
	}
	if repo.created.FailReason != constants.LoginLogFailReasonInternalError {
		t.Fatalf("expected default failure reason, got %q", repo.created.FailReason)
	}
	if repo.created.LoginSource != constants.LoginLogSourceWeb {
		t.Fatalf("expected default web source, got %q", repo.created.LoginSource)
	}
	if repo.created.ClientIP != "127.0.0.1" || repo.created.UserAgent != "test-agent" || repo.created.RequestID != "request-1" {
		t.Fatalf("expected surrounding whitespace to be trimmed: %#v", repo.created)
	}
}

func TestAuthzServiceRecordValidatesAndNormalizes(t *testing.T) {
	repo := &authzRepositoryStub{}
	service := NewAuthzService(repo)

	if err := service.Record(AuthzRecord{Action: "grant"}); err != nil {
		t.Fatalf("ignore invalid audit record: %v", err)
	}
	if repo.created != nil {
		t.Fatal("record without operator must be ignored")
	}

	err := service.Record(AuthzRecord{
		OperatorAdminID:  7,
		OperatorUsername: " root ",
		Action:           " grant ",
		Object:           " /admin/users ",
		Method:           " post ",
		RequestID:        " request-2 ",
	})
	if err != nil {
		t.Fatalf("record authz audit: %v", err)
	}
	if repo.created == nil {
		t.Fatal("expected authz audit log to be created")
	}
	if repo.created.OperatorUsername != "root" || repo.created.Action != "grant" || repo.created.Object != "/admin/users" {
		t.Fatalf("expected text fields to be trimmed: %#v", repo.created)
	}
	if repo.created.Method != "POST" || repo.created.RequestID != "request-2" {
		t.Fatalf("expected method and request id normalization: %#v", repo.created)
	}
}

type dataAccessRepositoryStub struct {
	created *domain.DataAccessLog
	err     error
}

func (s *dataAccessRepositoryStub) Create(item *domain.DataAccessLog) error {
	s.created = item
	return s.err
}

func (s *dataAccessRepositoryStub) List(contract.DataAccessFilter) ([]domain.DataAccessLog, int64, error) {
	return nil, 0, nil
}

func TestDataAccessServiceRecordValidatesAndNormalizes(t *testing.T) {
	repo := &dataAccessRepositoryStub{}
	service := NewDataAccessService(repo)

	// 与权限审计不同：非法输入必须显式报错，供调用方 fail-closed，不能静默通过。
	if err := service.Record(DataAccessRecord{Action: "download", ResourceID: 1}); !errors.Is(err, ErrDataAccessInvalidInput) {
		t.Fatalf("missing resource type must fail, got %v", err)
	}
	if err := service.Record(DataAccessRecord{ResourceType: "fulfillment", ResourceID: 1}); !errors.Is(err, ErrDataAccessInvalidInput) {
		t.Fatalf("missing action must fail, got %v", err)
	}
	if err := service.Record(DataAccessRecord{ResourceType: "fulfillment", Action: "download"}); !errors.Is(err, ErrDataAccessInvalidInput) {
		t.Fatalf("missing operator must fail, got %v", err)
	}
	if err := service.Record(DataAccessRecord{ResourceType: "fulfillment", Action: "download", OperatorAdminID: 1, RecordCount: -1}); !errors.Is(err, ErrDataAccessInvalidInput) {
		t.Fatalf("negative record count must fail, got %v", err)
	}
	if repo.created != nil {
		t.Fatal("invalid records must not reach the store")
	}
	if err := NewDataAccessService(nil).Record(DataAccessRecord{ResourceType: "fulfillment", Action: "download", OperatorAdminID: 1}); !errors.Is(err, ErrDataAccessRecorderUnavailable) {
		t.Fatalf("missing repo must fail loudly, got %v", err)
	}

	if err := service.Record(DataAccessRecord{
		ResourceType:     " fulfillment ",
		ResourceID:       88,
		ResourceNo:       " ORD-88 ",
		OperatorAdminID:  7,
		OperatorUsername: " root ",
		Action:           " download ",
		RecordCount:      3,
		RequestID:        " request-3 ",
	}); err != nil {
		t.Fatalf("record data access audit: %v", err)
	}
	if repo.created == nil {
		t.Fatal("expected data access audit log to be created")
	}
	if repo.created.ResourceType != "fulfillment" || repo.created.ResourceNo != "ORD-88" ||
		repo.created.OperatorUsername != "root" || repo.created.Action != "download" || repo.created.RequestID != "request-3" {
		t.Fatalf("expected text fields to be trimmed: %#v", repo.created)
	}
	if repo.created.RecordCount != 3 || repo.created.OperatorAdminID != 7 || repo.created.CreatedAt.IsZero() {
		t.Fatalf("expected numeric and time fields persisted: %#v", repo.created)
	}
}

func TestDataAccessServicePropagatesStoreErrors(t *testing.T) {
	repo := &dataAccessRepositoryStub{err: errors.New("db down")}
	service := NewDataAccessService(repo)
	if err := service.Record(DataAccessRecord{
		ResourceType: "fulfillment", Action: "download", OperatorAdminID: 1, ResourceID: 1,
	}); err == nil {
		t.Fatal("store failure must surface so the caller can fail closed")
	}
	if _, _, err := NewDataAccessService(nil).List(contract.DataAccessFilter{}); !errors.Is(err, ErrDataAccessRecorderUnavailable) {
		t.Fatalf("list without repo must fail loudly, got %v", err)
	}
}

// TestDataAccessServiceClampsFieldsToColumnWidth 入库前把会变长的字段 clamp 到列宽。
//
// 为什么必须靠断言长度而不是靠插入报错来证：本项目同时支持 SQLite 与 Postgres，
// SQLite 根本不校验 varchar 长度（超长值照插不误），本机测试永远是绿的；
// Postgres 严格模式则会因超长直接拒插——配合本服务的 fail-closed 语义，
// 一次本来完全合法的下载会被误判成审计失败而拒绝下发。所以这里只能在构造
// 记录时断言列宽收敛，报错路径在 SQLite 下测不出来。
//
// 注意：这不代表 fail-closed 变成「截断后永不失败」——store/依赖真失败时
// Record 仍返回错误（见 TestDataAccessServicePropagatesStoreErrors），截断只是
// 消除「可控输入规范化」这一类本不该发生的失败。
func TestDataAccessServiceClampsFieldsToColumnWidth(t *testing.T) {
	repo := &dataAccessRepositoryStub{}
	service := NewDataAccessService(repo)

	longASCII := strings.Repeat("r", 200)
	longCN := strings.Repeat("审计用户名超长", 20) // 140 rune，全部多字节
	if err := service.Record(DataAccessRecord{
		ResourceType:     "fulfillment",
		ResourceID:       7,
		ResourceNo:       longASCII,
		OperatorAdminID:  7,
		OperatorUsername: longCN,
		Action:           "download",
		RecordCount:      1,
		RequestID:        longASCII,
	}); err != nil {
		t.Fatalf("record with oversized fields: %v", err)
	}
	created := repo.created
	if created == nil {
		t.Fatal("expected record created")
	}
	if utf8.RuneCountInString(created.RequestID) != 64 || !strings.HasPrefix(created.RequestID, "rrrr") {
		t.Fatalf("request_id must clamp to varchar(64): len=%d", utf8.RuneCountInString(created.RequestID))
	}
	if utf8.RuneCountInString(created.ResourceNo) != 64 {
		t.Fatalf("resource_no must clamp to varchar(64): len=%d", utf8.RuneCountInString(created.ResourceNo))
	}
	if got := utf8.RuneCountInString(created.OperatorUsername); got != 100 {
		t.Fatalf("operator_username must clamp to varchar(100): len=%d", got)
	}
	// rune 截断证据：截断结果必须是完整 UTF-8 序列且是原串的 rune 前缀，无乱码。
	if !utf8.ValidString(created.OperatorUsername) {
		t.Fatalf("clamped username is not valid UTF-8: %q", created.OperatorUsername)
	}
	if !strings.HasPrefix(longCN, created.OperatorUsername) {
		t.Fatalf("clamped username is not a rune prefix of the input: %q", created.OperatorUsername)
	}
}

func TestClampToWidth(t *testing.T) {
	tests := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"shorter than width", "abc", 10, "abc"},
		{"exact width", "abcd", 4, "abcd"},
		{"ascii truncation", "abcdef", 4, "abcd"},
		{"cjk rune truncation", "交付内容审计", 3, "交付内"},
		{"zero width", "abc", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clampToWidth(tt.in, tt.n); got != tt.want {
				t.Fatalf("clampToWidth(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
			}
		})
	}
}
