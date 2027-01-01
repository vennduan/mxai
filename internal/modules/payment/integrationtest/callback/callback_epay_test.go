package paymentcallback_test

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/dujiao-next/internal/constants"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	paymentapp "github.com/dujiao-next/internal/modules/payment/application"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	epayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/epay"
	paymentprovider "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	paymentgormstore "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"
	paymentcallback "github.com/dujiao-next/internal/modules/payment/transport/http/callback"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletgormstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

const (
	epayTestMerchantID  = "1001"
	epayTestMerchantKey = "key-001"
	epayTestRechargeNo  = "WREPAYE2E0001"
	epayTestTradeNo     = "EPAYTRADE0001"
	epayTestRechargeAmt = "1.00"
)

type epayCallbackFixture struct {
	db          *gorm.DB
	handler     *paymentcallback.Handler
	paymentRepo paymentcontract.Store
	walletRepo  walletcontract.Repository
	user        *userdomain.User
	channel     *paymentdomain.PaymentChannel
	payment     *paymentdomain.Payment
	recharge    *walletdomain.RechargeOrder
	account     *walletdomain.Account
}

// newEpayCallbackFixture 搭一个最小可用的 epay form 回调链路：
// HTTP handler → payment.HandleSyncCallback → epay adapter 验签/归属 → 钱包充值入账。
// 直接用 sqlite memory + AutoMigrate + gin test mode，与 okpay e2e 样板同形态。
func newEpayCallbackFixture(t *testing.T) *epayCallbackFixture {
	t.Helper()

	gin.SetMode(gin.TestMode)

	dsn := fmt.Sprintf("file:payment_callback_epay_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&userdomain.User{},
		&paymentdomain.PaymentChannel{},
		&paymentdomain.Payment{},
		&walletdomain.Account{},
		&walletdomain.RechargeOrder{},
		&walletdomain.Transaction{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	user := &userdomain.User{
		Email:        "epay-callback@example.com",
		PasswordHash: "hash",
		Status:       constants.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	channel := &paymentdomain.PaymentChannel{
		Name:            "EPAY-ALIPAY",
		ProviderType:    constants.PaymentProviderEpay,
		ChannelType:     constants.PaymentChannelTypeAlipay,
		InteractionMode: constants.PaymentInteractionRedirect,
		FeeRate:         money.FromDecimal(decimal.Zero),
		ConfigJSON: jsonmap.JSON{
			"gateway_url":  "https://epay.example.com",
			"epay_version": "v1",
			"merchant_id":  epayTestMerchantID,
			"merchant_key": epayTestMerchantKey,
			"notify_url":   "https://api.example.com/api/v1/payments/callback",
			"return_url":   "https://shop.example.com/pay",
			"sign_type":    "MD5",
		},
		IsActive:  true,
		SortOrder: 10,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Create(channel).Error; err != nil {
		t.Fatalf("create channel failed: %v", err)
	}

	// 钱包充值支付：OrderID=0 走 handleWalletRechargeCallback 分支；
	// GatewayOrderNo 就是网关侧商户单号（= 充值单号），回调按 out_trade_no 反查。
	payment := &paymentdomain.Payment{
		OrderID:         0,
		ChannelID:       channel.ID,
		ProviderType:    channel.ProviderType,
		ChannelType:     channel.ChannelType,
		InteractionMode: channel.InteractionMode,
		Amount:          money.FromDecimal(decimal.NewFromFloat(1)),
		FeeRate:         money.FromDecimal(decimal.Zero),
		FeeAmount:       money.FromDecimal(decimal.Zero),
		Currency:        "CNY",
		Status:          constants.PaymentStatusInitiated,
		GatewayOrderNo:  epayTestRechargeNo,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := db.Create(payment).Error; err != nil {
		t.Fatalf("create payment failed: %v", err)
	}

	recharge := &walletdomain.RechargeOrder{
		RechargeNo:      epayTestRechargeNo,
		UserID:          user.ID,
		PaymentID:       payment.ID,
		ChannelID:       channel.ID,
		ProviderType:    channel.ProviderType,
		ChannelType:     channel.ChannelType,
		InteractionMode: channel.InteractionMode,
		Amount:          money.FromDecimal(decimal.NewFromFloat(1)),
		PayableAmount:   money.FromDecimal(decimal.NewFromFloat(1)),
		FeeRate:         money.FromDecimal(decimal.Zero),
		FeeAmount:       money.FromDecimal(decimal.Zero),
		Currency:        "CNY",
		Status:          constants.WalletRechargeStatusPending,
		Remark:          "余额充值",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := db.Create(recharge).Error; err != nil {
		t.Fatalf("create recharge failed: %v", err)
	}

	account := &walletdomain.Account{
		UserID:    user.ID,
		Balance:   money.FromDecimal(decimal.Zero),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Create(account).Error; err != nil {
		t.Fatalf("create wallet account failed: %v", err)
	}

	secret := "test-guest-credential-secret-with-32-bytes"
	paymentRepo := paymentgormstore.New(db, secret)
	channelRepo := paymentgormstore.NewChannelStore(db)
	walletStore := walletgormstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{Repository: walletStore, Transactions: walletStore})

	registry := paymentprovider.NewRegistry()
	registry.Register(constants.PaymentProviderEpay, "", epayadapter.NewEpayAdapter())

	paymentService := paymentapp.NewPaymentService(paymentapp.PaymentServiceOptions{
		PaymentStore:            paymentRepo,
		ChannelStore:            channelRepo,
		WalletRepo:              walletStore,
		WalletService:           walletSvc,
		ExpireMinutes:           15,
		PaymentProviderRegistry: registry,
	})

	return &epayCallbackFixture{
		db:          db,
		handler:     paymentcallback.NewHandler(callbackServiceTestAdapter{payments: paymentService}, paymentRepo, channelRepo, nil),
		paymentRepo: paymentRepo,
		walletRepo:  walletStore,
		user:        user,
		channel:     channel,
		payment:     payment,
		recharge:    recharge,
		account:     account,
	}
}

// epayV1Fields 按 epay 真实 form 回调字段形态构造参数，并附上有效 MD5 签名。
// 签名原文与 epay.buildSignContent 完全一致：键升序、跳过空值与 sign/sign_type。
func epayV1Fields(params map[string]string, merchantKey string) url.Values {
	fields := url.Values{}
	for key, value := range params {
		fields.Set(key, value)
	}
	fields.Set("sign_type", "MD5")
	fields.Set("sign", epayV1Sign(params, merchantKey))
	return fields
}

func epayV1Sign(params map[string]string, merchantKey string) string {
	keys := make([]string, 0, len(params))
	for key, value := range params {
		if value == "" || key == "sign" || key == "sign_type" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, fmt.Sprintf("%s=%s", key, params[key]))
	}
	sum := md5.Sum([]byte(strings.Join(pairs, "&") + merchantKey))
	return strings.ToLower(hex.EncodeToString(sum[:]))
}

func (f *epayCallbackFixture) postForm(t *testing.T, fields url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments/callback", strings.NewReader(fields.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	f.handler.PaymentCallback(c)
	return w
}

func (f *epayCallbackFixture) successParams() map[string]string {
	return map[string]string{
		"pid":          epayTestMerchantID,
		"type":         "alipay",
		"out_trade_no": epayTestRechargeNo,
		"trade_no":     epayTestTradeNo,
		"trade_status": constants.EpayTradeStatusSuccess,
		"money":        epayTestRechargeAmt,
		"name":         "wallet recharge",
	}
}

func (f *epayCallbackFixture) reloadPayment(t *testing.T) *paymentdomain.Payment {
	t.Helper()
	payment, err := f.paymentRepo.GetByID(f.payment.ID)
	if err != nil {
		t.Fatalf("reload payment failed: %v", err)
	}
	return payment
}

func (f *epayCallbackFixture) reloadRecharge(t *testing.T) *walletdomain.RechargeOrder {
	t.Helper()
	recharge, err := f.walletRepo.GetRechargeOrderByPaymentID(f.payment.ID)
	if err != nil {
		t.Fatalf("reload recharge failed: %v", err)
	}
	return recharge
}

func (f *epayCallbackFixture) accountBalance(t *testing.T) decimal.Decimal {
	t.Helper()
	account, err := f.walletRepo.GetAccountByUserID(f.user.ID)
	if err != nil {
		t.Fatalf("reload wallet account failed: %v", err)
	}
	if account == nil {
		t.Fatalf("wallet account missing")
	}
	return account.Balance.Decimal
}

func (f *epayCallbackFixture) countRechargeTransactions(t *testing.T) int64 {
	t.Helper()
	var count int64
	reference := fmt.Sprintf("recharge:%d:success", f.recharge.ID)
	if err := f.db.Model(&walletdomain.Transaction{}).
		Where("type = ? AND reference = ?", constants.WalletTxnTypeRecharge, reference).
		Count(&count).Error; err != nil {
		t.Fatalf("count wallet transactions failed: %v", err)
	}
	return count
}

// TestPaymentCallbackHandlesEpayWalletRecharge 正向：签名有效 + 金额一致 + 订单号一致 ⇒ 钱包入账。
func TestPaymentCallbackHandlesEpayWalletRecharge(t *testing.T) {
	fixture := newEpayCallbackFixture(t)

	w := fixture.postForm(t, epayV1Fields(fixture.successParams(), epayTestMerchantKey))

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body %s", w.Code, w.Body.String())
	}
	if strings.TrimSpace(w.Body.String()) != constants.EpayCallbackSuccess {
		t.Fatalf("expected epay success ack, got %q", w.Body.String())
	}

	payment := fixture.reloadPayment(t)
	if payment == nil || payment.Status != constants.PaymentStatusSuccess {
		t.Fatalf("payment should be success: %+v", payment)
	}

	recharge := fixture.reloadRecharge(t)
	if recharge == nil || recharge.Status != constants.WalletRechargeStatusSuccess {
		t.Fatalf("recharge should be success: %+v", recharge)
	}

	if got := fixture.accountBalance(t); !got.Equal(decimal.NewFromFloat(1)) {
		t.Fatalf("wallet balance should be 1.00, got %s", got)
	}
	if count := fixture.countRechargeTransactions(t); count != 1 {
		t.Fatalf("expected 1 recharge wallet transaction, got %d", count)
	}
}

// TestPaymentCallbackRejectsEpayInvalidSignature 反向：sign 改坏 ⇒ 不入账，payment/钱包不变。
func TestPaymentCallbackRejectsEpayInvalidSignature(t *testing.T) {
	fixture := newEpayCallbackFixture(t)

	fields := epayV1Fields(fixture.successParams(), epayTestMerchantKey)
	fields.Set("sign", "deadbeefdeadbeefdeadbeefdeadbeef")

	w := fixture.postForm(t, fields)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 (epay retry contract), got %d", w.Code)
	}
	if strings.TrimSpace(w.Body.String()) != constants.EpayCallbackFail {
		t.Fatalf("expected epay fail ack, got %q", w.Body.String())
	}

	assertEpayCallbackNotCredited(t, fixture)
}

// TestPaymentCallbackRejectsEpayForeignPid 反向：pid 不归属（签名本身对该 pid 有效）⇒ 归属校验拒绝，不入账。
func TestPaymentCallbackRejectsEpayForeignPid(t *testing.T) {
	fixture := newEpayCallbackFixture(t)

	params := fixture.successParams()
	params["pid"] = "9999" // 别的商户；用该 pid 重新计算签名，专门验证归属校验而非验签校验
	w := fixture.postForm(t, epayV1Fields(params, epayTestMerchantKey))

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 (epay retry contract), got %d", w.Code)
	}
	if strings.TrimSpace(w.Body.String()) != constants.EpayCallbackFail {
		t.Fatalf("expected epay fail ack, got %q", w.Body.String())
	}

	assertEpayCallbackNotCredited(t, fixture)
}

// TestPaymentCallbackEpayUnknownOrderNo 交换验证：out_trade_no 指向库里不存在的单号 ⇒ 找不到单、不入账。
func TestPaymentCallbackEpayUnknownOrderNo(t *testing.T) {
	fixture := newEpayCallbackFixture(t)

	params := fixture.successParams()
	params["out_trade_no"] = "WR-NOT-EXIST-9999"
	w := fixture.postForm(t, epayV1Fields(params, epayTestMerchantKey))

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 (epay retry contract), got %d", w.Code)
	}
	if strings.TrimSpace(w.Body.String()) != constants.EpayCallbackFail {
		t.Fatalf("expected epay fail ack, got %q", w.Body.String())
	}

	assertEpayCallbackNotCredited(t, fixture)
}

func assertEpayCallbackNotCredited(t *testing.T, fixture *epayCallbackFixture) {
	t.Helper()

	payment := fixture.reloadPayment(t)
	if payment == nil || payment.Status != constants.PaymentStatusInitiated {
		t.Fatalf("payment should remain initiated: %+v", payment)
	}
	recharge := fixture.reloadRecharge(t)
	if recharge == nil || recharge.Status != constants.WalletRechargeStatusPending {
		t.Fatalf("recharge should remain pending: %+v", recharge)
	}
	if got := fixture.accountBalance(t); !got.IsZero() {
		t.Fatalf("wallet balance should stay 0, got %s", got)
	}
	if count := fixture.countRechargeTransactions(t); count != 0 {
		t.Fatalf("expected no recharge transaction, got %d", count)
	}
}
