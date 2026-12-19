package application

import (
	"errors"
	"testing"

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
