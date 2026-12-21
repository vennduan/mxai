package channels_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	paymentgormstore "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"
	paymenthttp "github.com/dujiao-next/internal/modules/payment/transport/http"

	"github.com/dujiao-next/internal/constants"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// channelCatalogFixture 让 HTTP handler 直接跑在真实 ChannelStore 上，
// 这样「请求体 is_active=false → 落库 false → 响应 false」是一条完整链路。
type channelCatalogFixture struct {
	store *paymentgormstore.ChannelStore
}

func (f channelCatalogFixture) ValidateChannel(*paymentdomain.PaymentChannel) error { return nil }

func (f channelCatalogFixture) GetChannel(id uint) (*paymentdomain.PaymentChannel, error) {
	return f.store.GetByID(id)
}

func (f channelCatalogFixture) ListChannels(paymenthttp.AdminChannelListFilter) ([]paymentdomain.PaymentChannel, int64, error) {
	return nil, 0, nil
}

func (f channelCatalogFixture) Create(channel *paymentdomain.PaymentChannel) error {
	return f.store.Create(channel)
}

func (f channelCatalogFixture) Update(channel *paymentdomain.PaymentChannel) error {
	return f.store.Update(channel)
}

func (f channelCatalogFixture) Delete(id uint) error { return f.store.Delete(id) }

func (f channelCatalogFixture) TestChannelSecurity(context.Context, uint) (*paymentcontract.GatewaySecurityTestResult, error) {
	return nil, nil
}

func setupChannelStoreDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:payment_channel_is_active_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&paymentdomain.PaymentChannel{}); err != nil {
		t.Fatalf("migrate payment channel failed: %v", err)
	}
	return db
}

func newInactiveChannelFixture(name string) *paymentdomain.PaymentChannel {
	return &paymentdomain.PaymentChannel{
		Name:            name,
		ProviderType:    constants.PaymentProviderOfficial,
		ChannelType:     constants.PaymentChannelTypeWechat,
		InteractionMode: constants.PaymentInteractionRedirect,
		IsActive:        false,
	}
}

func readChannelFromDB(t *testing.T, db *gorm.DB, id uint) paymentdomain.PaymentChannel {
	t.Helper()
	var stored paymentdomain.PaymentChannel
	if err := db.Where("id = ?", id).First(&stored).Error; err != nil {
		t.Fatalf("reload payment channel %d failed: %v", id, err)
	}
	return stored
}

// TestChannelStoreCreatePersistsExplicitInactiveFlag 覆盖 store 级修复：
// IsActive 带 default:true，GORM Create 会省略 false 并让数据库 DEFAULT true 生效。
func TestChannelStoreCreatePersistsExplicitInactiveFlag(t *testing.T) {
	db := setupChannelStoreDB(t)
	store := paymentgormstore.NewChannelStore(db)

	channel := newInactiveChannelFixture("inactive-store-channel")
	if err := store.Create(channel); err != nil {
		t.Fatalf("create payment channel failed: %v", err)
	}

	stored := readChannelFromDB(t, db, channel.ID)
	if stored.IsActive {
		t.Fatalf("reloaded payment channel is_active should be false, got %v", stored.IsActive)
	}
	if channel.IsActive {
		t.Fatalf("in-memory payment channel is_active should be false after create, got %v", channel.IsActive)
	}
}

// TestAdminCreatePaymentChannelHonorsExplicitInactiveFlag 覆盖 handler 级修复：
// POST 显式带 is_active=false 时，传给 store 的对象与响应体都必须是 false。
func TestAdminCreatePaymentChannelHonorsExplicitInactiveFlag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupChannelStoreDB(t)
	handler := paymenthttp.NewAdminChannelHandler(channelCatalogFixture{store: paymentgormstore.NewChannelStore(db)})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/admin/payment-channels", strings.NewReader(
		`{"name":"inactive-handler-channel","provider_type":"official","channel_type":"wechat","interaction_mode":"redirect","is_active":false}`,
	))
	ctx.Request.Header.Set("Content-Type", "application/json")

	handler.CreatePaymentChannel(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status code %d: %s", recorder.Code, recorder.Body.String())
	}
	var envelope struct {
		StatusCode int `json:"status_code"`
		Data       struct {
			ID       uint `json:"id"`
			IsActive bool `json:"is_active"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response failed: %v (body=%s)", err, recorder.Body.String())
	}
	if envelope.Data.IsActive {
		t.Fatalf("response is_active should be false, got body=%s", recorder.Body.String())
	}
	if envelope.Data.ID == 0 {
		t.Fatalf("response should carry the created channel id, got body=%s", recorder.Body.String())
	}

	stored := readChannelFromDB(t, db, envelope.Data.ID)
	if stored.IsActive {
		t.Fatalf("reloaded payment channel is_active should be false, got %v", stored.IsActive)
	}
}

// TestAdminCreatePaymentChannelDefaultsToActive 锁定既有默认语义：
// 请求体省略 is_active 时，落库与响应都必须是 true。
func TestAdminCreatePaymentChannelDefaultsToActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupChannelStoreDB(t)
	handler := paymenthttp.NewAdminChannelHandler(channelCatalogFixture{store: paymentgormstore.NewChannelStore(db)})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/admin/payment-channels", strings.NewReader(
		`{"name":"default-active-channel","provider_type":"official","channel_type":"wechat","interaction_mode":"redirect"}`,
	))
	ctx.Request.Header.Set("Content-Type", "application/json")

	handler.CreatePaymentChannel(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status code %d: %s", recorder.Code, recorder.Body.String())
	}
	var envelope struct {
		Data struct {
			ID       uint `json:"id"`
			IsActive bool `json:"is_active"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response failed: %v (body=%s)", err, recorder.Body.String())
	}
	if !envelope.Data.IsActive {
		t.Fatalf("response is_active should default to true, got body=%s", recorder.Body.String())
	}

	stored := readChannelFromDB(t, db, envelope.Data.ID)
	if !stored.IsActive {
		t.Fatalf("reloaded payment channel is_active should default to true, got %v", stored.IsActive)
	}
}

// TestChannelStoreUpdatePersistsInactiveFlag 锁住更新路径现状：
// PUT is_active=false 走 Save 全字段写入，必须落库 false。
func TestChannelStoreUpdatePersistsInactiveFlag(t *testing.T) {
	db := setupChannelStoreDB(t)
	store := paymentgormstore.NewChannelStore(db)

	channel := newInactiveChannelFixture("update-inactive-channel")
	channel.IsActive = true
	if err := store.Create(channel); err != nil {
		t.Fatalf("create payment channel failed: %v", err)
	}
	channel.IsActive = false
	if err := store.Update(channel); err != nil {
		t.Fatalf("update payment channel failed: %v", err)
	}

	stored := readChannelFromDB(t, db, channel.ID)
	if stored.IsActive {
		t.Fatalf("reloaded payment channel is_active should be false after update, got %v", stored.IsActive)
	}
}
