package orderhttp

import (
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/i18n"
	"github.com/dujiao-next/internal/shared/csvescape"
	"github.com/dujiao-next/internal/shared/jsonmap"

	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"

	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"

	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"

	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

var (
	ErrOrderNotFound         = errors.New("order not found")
	ErrOrderStatusInvalid    = errors.New("order status invalid")
	ErrGuestOrderNotFound    = errors.New("guest order not found")
	ErrOrderCancelNotAllowed = errors.New("order cancel not allowed")
)

// OrderListFilter 管理端订单列表过滤。
type OrderListFilter struct {
	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	Status         string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	SortBy         string
	SortOrder      string
}

// OrderQuery 管理端订单查询与状态更新端口。
//
// ExportOrderIDs / ExportOrdersByIDs 是导出专用的无写副作用读路径（ID 快照分页），
// 与 ListOrdersForAdmin 的区别：后者读取时懒同步过期/退款状态（会改库并就地改写
// 返回行），导出若沿用它分页，第 1 页就会把筛选命中的过期单改出结果集，
// 后续页 offset 落空、静默缺行。
type OrderQuery interface {
	ListOrdersForAdmin(filter OrderListFilter) ([]orderdomain.Order, int64, error)
	GetOrderForAdmin(orderID uint) (*orderdomain.Order, error)
	UpdateOrderStatus(orderID uint, status string) (*orderdomain.Order, error)
	ExportOrderIDs(filter OrderListFilter, limit int) ([]uint, error)
	ExportOrdersByIDs(ids []uint) ([]orderdomain.Order, error)
}

// UserDirectory 用户目录端口。
type UserDirectory interface {
	ListByIDs(ids []uint) ([]userdomain.User, error)
	GetByID(id uint) (*userdomain.User, error)
}

// CouponLookup 优惠券查询端口。
type CouponLookup interface {
	GetByID(id uint) (*coupondomain.Coupon, error)
}

// PromotionLookup 活动价查询端口。
type PromotionLookup interface {
	GetByID(id uint) (*promotiondomain.Promotion, error)
}

// PaymentDirectory 支付记录查询端口。
type PaymentDirectory interface {
	ListByOrderID(orderID uint) ([]paymentdomain.Payment, error)
}

// PaymentChannelDirectory 支付渠道查询端口。
type PaymentChannelDirectory interface {
	ListByIDs(ids []uint) ([]paymentdomain.PaymentChannel, error)
}

// AccountingPolicy 订单利润统计口径端口。
type AccountingPolicy interface {
	// RefundReversesCost 退款时是否按比例冲回成本，与仪表盘利润口径保持一致。
	RefundReversesCost() bool
}

// AdminHandler 处理后台订单 HTTP。
type AdminHandler struct {
	orders     OrderQuery
	users      UserDirectory
	coupons    CouponLookup
	promotions PromotionLookup
	payments   PaymentDirectory
	channels   PaymentChannelDirectory
	accounting AccountingPolicy
}

func NewAdminHandler(
	orders OrderQuery,
	users UserDirectory,
	coupons CouponLookup,
	promotions PromotionLookup,
	payments PaymentDirectory,
	channels PaymentChannelDirectory,
	accounting AccountingPolicy,
) *AdminHandler {
	if orders == nil || users == nil || coupons == nil || promotions == nil || payments == nil || channels == nil || accounting == nil {
		panic("order admin handler: required dependency is nil")
	}
	return &AdminHandler{
		orders:     orders,
		users:      users,
		coupons:    coupons,
		promotions: promotions,
		payments:   payments,
		channels:   channels,
		accounting: accounting,
	}
}

// AdminOrderListItem 管理端订单列表返回
type AdminOrderListItem struct {
	orderdomain.Order
	UserEmail       string `json:"user_email,omitempty"`
	UserDisplayName string `json:"user_display_name,omitempty"`
}

// AdminOrderPaymentItem 管理端订单详情中的支付项
type AdminOrderPaymentItem struct {
	paymentdomain.Payment
	ChannelName        string `json:"channel_name"`
	DisplayChannelType string `json:"display_channel_type,omitempty"`
}

// AdminOrderDetail 管理端订单详情返回
type AdminOrderDetail struct {
	orderdomain.Order
	UserEmail       string                  `json:"user_email,omitempty"`
	UserDisplayName string                  `json:"user_display_name,omitempty"`
	CouponCode      string                  `json:"coupon_code,omitempty"`
	PromotionName   string                  `json:"promotion_name,omitempty"`
	Payments        []AdminOrderPaymentItem `json:"payments,omitempty"`
	// RefundReversesCost 为 true 时，订单详情利润在退款时按比例冲回成本。
	RefundReversesCost bool `json:"refund_reverses_cost"`
}

// AdminListOrders 管理端订单列表
func (h *AdminHandler) AdminListOrders(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)

	status := strings.TrimSpace(c.Query("status"))
	userIDRaw := c.Query("user_id")
	userKeyword := strings.TrimSpace(c.Query("user_keyword"))
	orderNo := strings.TrimSpace(c.Query("order_no"))
	guestEmail := strings.TrimSpace(c.Query("guest_email"))

	createdFrom, createdTo, err := ginutil.ParseQueryTimeRange(c, "created_from", "created_to")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var userID uint
	userID, _ = ginutil.ParseQueryUint(userIDRaw, false)

	productKeyword := strings.TrimSpace(c.Query("product_keyword"))
	sortBy := strings.TrimSpace(c.Query("sort_by"))
	sortOrder := strings.TrimSpace(c.Query("sort_order"))

	orders, total, err := h.orders.ListOrdersForAdmin(OrderListFilter{
		Page:           page,
		PageSize:       pageSize,
		UserID:         userID,
		UserKeyword:    userKeyword,
		Status:         status,
		OrderNo:        orderNo,
		GuestEmail:     guestEmail,
		ProductKeyword: productKeyword,
		CreatedFrom:    createdFrom,
		CreatedTo:      createdTo,
		SortBy:         sortBy,
		SortOrder:      sortOrder,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	pagination := response.BuildPagination(page, pageSize, total)
	userMap := map[uint]userdomain.User{}
	userIDs := make([]uint, 0, len(orders))
	seen := map[uint]struct{}{}
	for _, order := range orders {
		if order.UserID == 0 {
			continue
		}
		if _, ok := seen[order.UserID]; ok {
			continue
		}
		seen[order.UserID] = struct{}{}
		userIDs = append(userIDs, order.UserID)
	}
	if len(userIDs) > 0 {
		users, err := h.users.ListByIDs(userIDs)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		for _, user := range users {
			userMap[user.ID] = user
		}
	}

	items := make([]AdminOrderListItem, 0, len(orders))
	for _, order := range orders {
		var email, displayName string
		if user, ok := userMap[order.UserID]; ok {
			email = user.Email
			displayName = user.DisplayName
		}
		// 列表不下发交付内容明文（卡密）：一行一单，一页多单全量下发等于把多份
		// 卡密灌进浏览器内存；payload 与同源的 delivery_data 一起清。
		// 详情接口仍按原口径截断返回，逐单下载仍带访问审计。
		order.OmitFulfillmentPayload()
		items = append(items, AdminOrderListItem{
			Order:           order,
			UserEmail:       email,
			UserDisplayName: displayName,
		})
	}

	response.SuccessWithPage(c, items, pagination)
}

// AdminGetOrder 管理端订单详情
func (h *AdminHandler) AdminGetOrder(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	order, err := h.orders.GetOrderForAdmin(orderID)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		}
		return
	}
	var email, displayName string
	if order.UserID != 0 {
		user, err := h.users.GetByID(order.UserID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if user != nil {
			email = user.Email
			displayName = user.DisplayName
		}
	}

	var couponCode string
	if order.CouponID != nil && *order.CouponID > 0 {
		coupon, err := h.coupons.GetByID(*order.CouponID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if coupon != nil {
			couponCode = coupon.Code
		}
	}

	var promotionName string
	if order.PromotionID != nil && *order.PromotionID > 0 {
		promotion, err := h.promotions.GetByID(*order.PromotionID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if promotion != nil {
			promotionName = promotion.Name
		}
	}

	promotionNameMap := make(map[uint]string)
	for i := range order.Items {
		item := order.Items[i]
		if item.PromotionID == nil || *item.PromotionID == 0 {
			continue
		}
		promotionID := *item.PromotionID
		if _, ok := promotionNameMap[promotionID]; ok {
			continue
		}
		promotion, err := h.promotions.GetByID(promotionID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if promotion != nil {
			promotionNameMap[promotionID] = promotion.Name
		} else {
			promotionNameMap[promotionID] = ""
		}
	}
	for i := range order.Children {
		for _, item := range order.Children[i].Items {
			if item.PromotionID == nil || *item.PromotionID == 0 {
				continue
			}
			promotionID := *item.PromotionID
			if _, ok := promotionNameMap[promotionID]; ok {
				continue
			}
			promotion, err := h.promotions.GetByID(promotionID)
			if err != nil {
				ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
				return
			}
			if promotion != nil {
				promotionNameMap[promotionID] = promotion.Name
			} else {
				promotionNameMap[promotionID] = ""
			}
		}
	}
	for i := range order.Items {
		item := &order.Items[i]
		if item.PromotionID == nil || *item.PromotionID == 0 {
			continue
		}
		item.PromotionName = promotionNameMap[*item.PromotionID]
	}
	for i := range order.Children {
		for j := range order.Children[i].Items {
			item := &order.Children[i].Items[j]
			if item.PromotionID == nil || *item.PromotionID == 0 {
				continue
			}
			item.PromotionName = promotionNameMap[*item.PromotionID]
		}
	}

	payments, err := h.payments.ListByOrderID(order.ID)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	channelNameMap, err := h.resolvePaymentChannelNames(payments)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	paymentItems := make([]AdminOrderPaymentItem, 0, len(payments))
	for _, payment := range payments {
		paymentItems = append(paymentItems, AdminOrderPaymentItem{
			Payment:            payment,
			ChannelName:        channelNameMap[payment.ChannelID],
			DisplayChannelType: paymentDisplayChannelType(payment),
		})
	}

	order.TruncateFulfillmentPayload()
	response.Success(c, AdminOrderDetail{
		Order:           *order,
		UserEmail:       email,
		UserDisplayName: displayName,
		CouponCode:      couponCode,
		PromotionName:   promotionName,
		Payments:        paymentItems,

		RefundReversesCost: h.accounting.RefundReversesCost(),
	})
}

func (h *AdminHandler) resolvePaymentChannelNames(payments []paymentdomain.Payment) (map[uint]string, error) {
	channelIDs := make([]uint, 0, len(payments))
	seen := make(map[uint]struct{})
	for _, payment := range payments {
		if payment.ChannelID == 0 {
			continue
		}
		if _, ok := seen[payment.ChannelID]; ok {
			continue
		}
		seen[payment.ChannelID] = struct{}{}
		channelIDs = append(channelIDs, payment.ChannelID)
	}
	result := make(map[uint]string)
	if len(channelIDs) == 0 {
		return result, nil
	}
	channels, err := h.channels.ListByIDs(channelIDs)
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		result[channel.ID] = channel.Name
	}
	return result, nil
}

func paymentDisplayChannelType(payment paymentdomain.Payment) string {
	if displayChannelType := strings.TrimSpace(payment.DisplayChannelType); displayChannelType != "" {
		return displayChannelType
	}
	value, ok := payment.ProviderPayload["display_channel_type"]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// AdminUpdateOrderStatusRequest 管理端更新订单状态请求
type AdminUpdateOrderStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// AdminUpdateOrderStatus 管理端更新订单状态
func (h *AdminHandler) AdminUpdateOrderStatus(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	var req AdminUpdateOrderStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	order, err := h.orders.UpdateOrderStatus(orderID, req.Status)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_status_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, order)
}

// adminOrderExportBatchSize 导出分页取数的大小，与支付导出保持同一量级：
// 分页流式写，避免把整张订单表一次性读进内存。
const adminOrderExportBatchSize = 500

// AdminOrderExportMaxRows 后台订单导出的默认行数上限。
//
// 上限存在的理由：导出是同步流式响应，行数没有边界时一次请求会长时间占住
// 连接与 goroutine，把数据库和 60s 写超时一起拖垮。瓶颈随驱动不同：
//   - SQLite：连接池固定单连接（MaxOpenConns=1，见 internal/config.ResolvePoolConfig），
//     导出期间其它请求全部排队；
//   - PostgreSQL：连接池默认 25 条（可配），导出只占其中一条，主要风险变成
//     60s 写超时与内存占用。
//
// 两种驱动下上限都成立，只是卡点不同。
// 超限必须返回明确的业务错误而不是静默截断——截断后的 CSV 看起来是完整文件，
// 运营会拿半份数据去对账。
const AdminOrderExportMaxRows = 50000

// AdminOrderExportRequest 后台订单导出入参。
//
// 字段与后台订单列表页的筛选项一一对应：导出的语义是「当前筛选结果」而不是全表。
// limit 只能下调（收紧）默认上限，不能突破 AdminOrderExportMaxRows。
type AdminOrderExportRequest struct {
	Status         string `json:"status"`
	UserID         uint   `json:"user_id"`
	UserKeyword    string `json:"user_keyword"`
	OrderNo        string `json:"order_no"`
	GuestEmail     string `json:"guest_email"`
	ProductKeyword string `json:"product_keyword"`
	CreatedFrom    string `json:"created_from"`
	CreatedTo      string `json:"created_to"`
	SortBy         string `json:"sort_by"`
	SortOrder      string `json:"sort_order"`
	Limit          int    `json:"limit"`
}

// adminOrderExportColumns 导出表头，列顺序即 CSV 列顺序，改动需同步测试。
//
// 脱敏口径：不含卡密明文，也不含交付内容本身（fulfillment.payload 就是自动发货
// 订单的卡密明文），只用 card_secret_delivered_count 给出「已交付卡密条数」计数；
// 同时不导出 cost_price——成本价属于采购/财务口径，订单列表页面并不展示。
// 其余字段与后台订单列表接口本来就返回的一致，不给后台新增泄露面。
var adminOrderExportColumns = []string{
	"id",
	"order_no",
	"status",
	"currency",
	"original_amount",
	"discount_amount",
	"total_amount",
	"wallet_paid_amount",
	"online_paid_amount",
	"refunded_amount",
	"user_id",
	"user_email",
	"user_display_name",
	"guest_email",
	"guest_locale",
	"client_ip",
	"coupon_id",
	"promotion_id",
	"affiliate_code",
	"reseller_id",
	"reseller_domain",
	"reseller_profit_amount",
	"buyer_note",
	"fulfillment_status",
	"card_secret_delivered_count",
	"item_count",
	"items",
	"created_at",
	"paid_at",
	"expires_at",
	"canceled_at",
	"updated_at",
}

// AdminExportOrders 后台导出订单 CSV：按当前筛选条件分页流式写。
func (h *AdminHandler) AdminExportOrders(c *gin.Context) {
	var req AdminOrderExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	createdFrom, err := ginutil.ParseTimeNullable(strings.TrimSpace(req.CreatedFrom))
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	createdTo, err := ginutil.ParseTimeNullable(strings.TrimSpace(req.CreatedTo))
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}

	maxRows := AdminOrderExportMaxRows
	if req.Limit > 0 && req.Limit < maxRows {
		maxRows = req.Limit
	}

	filter := OrderListFilter{
		Page:           1,
		PageSize:       adminOrderExportBatchSize,
		UserID:         req.UserID,
		UserKeyword:    strings.TrimSpace(req.UserKeyword),
		Status:         strings.TrimSpace(req.Status),
		OrderNo:        strings.TrimSpace(req.OrderNo),
		GuestEmail:     strings.TrimSpace(req.GuestEmail),
		ProductKeyword: strings.TrimSpace(req.ProductKeyword),
		CreatedFrom:    createdFrom,
		CreatedTo:      createdTo,
		SortBy:         strings.TrimSpace(req.SortBy),
		SortOrder:      strings.TrimSpace(req.SortOrder),
	}

	// ID 快照：先一次性拿齐命中 id（无写副作用），后续全部按快照分批取详情。
	// 上限判定取「快照再多要一条」：拿得到第 maxRows+1 条即超限。绝不能再走
	// ListOrdersForAdmin 分页——它每页读取都跑 lazy-cancel/refund-sync，既改库
	// 又就地改写返回行，第 1 页就会把筛选命中的过期单改出结果集，后续页静默缺行。
	ids, err := h.orders.ExportOrderIDs(filter, maxRows+1)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	total := int64(len(ids))
	if total > int64(maxRows) {
		ginutil.RequestLog(c).Warnw("admin_order_export_row_limit_exceeded",
			"limit", maxRows,
			"total", total,
			"operator_admin_id", c.GetUint("admin_id"),
		)
		msg := i18n.Sprintf(i18n.ResolveLocale(c), "error.order_export_too_many_rows", total, maxRows)
		ginutil.RespondErrorWithMsg(c, response.CodeBadRequest, msg, nil)
		return
	}

	filename := fmt.Sprintf("orders-%s.csv", time.Now().UTC().Format("20060102T150405Z"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	// 可核对信息放在响应头而不是首行注释：注释行会破坏标准 CSV 解析器与表格软件。
	c.Header("X-Export-Count", strconv.FormatInt(total, 10))
	c.Header("X-Export-Limit", strconv.Itoa(maxRows))

	locale := i18n.ResolveLocale(c)
	emailMap := make(map[uint]string)
	displayNameMap := make(map[uint]string)

	// 第一批先取行、先解析用户：此时 CSV 一个字节都还没写，失败还能返回业务错误。
	// 后续批次在 CSV 已开始流之后出错只能落日志（响应头与状态码早已发出，改不了）。
	firstEnd := adminOrderExportBatchSize
	if firstEnd > len(ids) {
		firstEnd = len(ids)
	}
	firstOrders, err := h.orders.ExportOrdersByIDs(ids[:firstEnd])
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if err := h.mergeAdminExportUserNames(firstOrders, emailMap, displayNameMap); err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	writer := csv.NewWriter(c.Writer)
	if err := writer.Write(adminOrderExportColumns); err != nil {
		ginutil.RequestLog(c).Errorw("admin_order_export_header_write_failed", "error", err)
		return
	}

	written := int64(0)
	writeBatch := func(orders []orderdomain.Order, page int) bool {
		for i := range orders {
			if err := writer.Write(buildAdminOrderExportRow(&orders[i], emailMap, displayNameMap, locale)); err != nil {
				ginutil.RequestLog(c).Errorw("admin_order_export_rows_write_failed", "page", page, "error", err)
				return false
			}
			written++
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			ginutil.RequestLog(c).Errorw("admin_order_export_flush_failed", "page", page, "error", err)
			return false
		}
		return true
	}

	page := 1
	if !writeBatch(firstOrders, page) {
		return
	}
	for start := firstEnd; start < len(ids); start += adminOrderExportBatchSize {
		end := start + adminOrderExportBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		page++
		orders, err := h.orders.ExportOrdersByIDs(ids[start:end])
		if err != nil {
			ginutil.RequestLog(c).Errorw("admin_order_export_batch_fetch_failed", "page", page, "error", err)
			return
		}
		// 每批补齐该批新出现用户的邮箱/昵称：map 只增不改，已查过的 UserID 不重查。
		if err := h.mergeAdminExportUserNames(orders, emailMap, displayNameMap); err != nil {
			ginutil.RequestLog(c).Errorw("admin_order_export_users_fetch_failed", "page", page, "error", err)
			return
		}
		if !writeBatch(orders, page) {
			return
		}
	}
	// 收尾 flush：空结果时循环体一次都不进，只写过的表头行需要在这里落盘。
	writer.Flush()
	if err := writer.Error(); err != nil {
		ginutil.RequestLog(c).Errorw("admin_order_export_flush_failed", "page", page, "error", err)
		return
	}
	// 快照 id 与实写行的差 = 建快照后被并发删除的订单（无行可写）。CSV 头已发出，
	// 无法再报错，必须留 Warn 级信号并带上两个数字，不许混在正常完成里。
	if written != total {
		ginutil.RequestLog(c).Warnw("admin_order_export_rows_missing_vs_snapshot",
			"declared", total,
			"written", written,
			"operator_admin_id", c.GetUint("admin_id"),
		)
	} else {
		ginutil.RequestLog(c).Infow("admin_order_export_completed",
			"rows", written,
			"total", total,
			"limit", maxRows,
			"operator_admin_id", c.GetUint("admin_id"),
		)
	}
}

// resolveAdminExportUserNames 批量补齐用户邮箱与昵称，口径与订单列表页一致。
func (h *AdminHandler) resolveAdminExportUserNames(orders []orderdomain.Order) (map[uint]string, map[uint]string, error) {
	return h.resolveExportUserNames(orders, nil)
}

// mergeAdminExportUserNames 解析本批订单出现、且累计 map 里还没有的 UserID，
// 并把结果并入累计 map（只增不改）。导出按批翻页时调用：历史已查用户不重复查询，
// 已有条目不被覆盖；漏了这步则第 501 单起两列静默为空。
func (h *AdminHandler) mergeAdminExportUserNames(orders []orderdomain.Order, emailMap, displayNameMap map[uint]string) error {
	known := func(userID uint) bool {
		_, emailOK := emailMap[userID]
		_, nameOK := displayNameMap[userID]
		return emailOK && nameOK
	}
	emails, names, err := h.resolveExportUserNames(orders, known)
	if err != nil {
		return err
	}
	for userID, email := range emails {
		emailMap[userID] = email
	}
	for userID, name := range names {
		displayNameMap[userID] = name
	}
	return nil
}

// resolveExportUserNames 按订单收集 UserID 去重（跳过 0 游客单），known 命中则跳过，
// 一次 ListByIDs 取回。已在 users 表命中的 UserID 无论邮箱/昵称是否为空都会写入
// key、后续页不再重查；查不到的 UserID（用户已删除或从未存在）key 永不落地，
// 会在其出现的每一页各重查一次——每页至多一次批量查询、页数有行数上限兜底，
// 属有界成本，换取「已解决的不重查」这条主保证。
func (h *AdminHandler) resolveExportUserNames(orders []orderdomain.Order, known func(uint) bool) (map[uint]string, map[uint]string, error) {
	emails := make(map[uint]string, len(orders))
	displayNames := make(map[uint]string, len(orders))
	userIDs := make([]uint, 0, len(orders))
	seen := make(map[uint]struct{}, len(orders))
	for i := range orders {
		userID := orders[i].UserID
		if userID == 0 {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		if known != nil && known(userID) {
			continue
		}
		seen[userID] = struct{}{}
		userIDs = append(userIDs, userID)
	}
	if len(userIDs) == 0 {
		return emails, displayNames, nil
	}
	users, err := h.users.ListByIDs(userIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, user := range users {
		emails[user.ID] = user.Email
		displayNames[user.ID] = user.DisplayName
	}
	return emails, displayNames, nil
}

// buildAdminOrderExportRow 组装一行导出单元格，转义口径见 internal/shared/csvescape。
//
//   - 自由文本列（订单号、状态、币种、邮箱、昵称、客户端 IP、买家备注、订单项……）过
//     csvescape.Text：这些值全部外部可控，而导出的 CSV 会被下载、转发、长期留在运营本机，
//     威胁模型高于只在后台页面上看一遍，须防止其在表格软件里被当成公式执行。
//   - 金额（Amount.String()）、ID、时间戳、计数列原样写出，刻意不经 Text：ID / 计数 / 时间戳
//     由 FormatUint 与 RFC3339 产出、首字符恒为数字或字母，本就不会命中公式起始符；金额由
//     decimal.StringFixed 产出，负数会以 - 开头、确实命中起始符，但给数值加前导单引号会让
//     运营复制出坏金额——把安全修复变成出货事故的代价更高，故这类列按 Raw 口径保持原样。
func buildAdminOrderExportRow(
	order *orderdomain.Order,
	emailMap map[uint]string,
	displayNameMap map[uint]string,
	locale string,
) []string {
	return []string{
		strconv.FormatUint(uint64(order.ID), 10),
		csvescape.Text(order.OrderNo),
		csvescape.Text(order.Status),
		csvescape.Text(order.Currency),
		order.OriginalAmount.String(),
		order.DiscountAmount.String(),
		order.TotalAmount.String(),
		order.WalletPaidAmount.String(),
		order.OnlinePaidAmount.String(),
		order.RefundedAmount.String(),
		strconv.FormatUint(uint64(order.UserID), 10),
		csvescape.Text(emailMap[order.UserID]),
		csvescape.Text(displayNameMap[order.UserID]),
		csvescape.Text(order.GuestEmail),
		csvescape.Text(order.GuestLocale),
		csvescape.Text(order.ClientIP),
		formatOptionalAdminExportUint(order.CouponID),
		formatOptionalAdminExportUint(order.PromotionID),
		csvescape.Text(order.AffiliateCode),
		formatOptionalAdminExportUint(order.ResellerID),
		csvescape.Text(order.ResellerDomain),
		order.ResellerProfitAmount.String(),
		csvescape.Text(order.BuyerNote),
		csvescape.Text(adminOrderExportFulfillmentStatus(order)),
		strconv.Itoa(adminOrderExportSecretCount(order)),
		strconv.Itoa(len(order.Items)),
		csvescape.Text(adminOrderExportItemsText(order, locale)),
		formatAdminExportTime(order.CreatedAt),
		formatOptionalAdminExportTime(order.PaidAt),
		formatOptionalAdminExportTime(order.ExpiresAt),
		formatOptionalAdminExportTime(order.CanceledAt),
		formatAdminExportTime(order.UpdatedAt),
	}
}

// adminOrderExportItemsText 把订单项压成一个可读单元格：
// 「商品名 x数量 @售价」，多项以 " | " 分隔。只带售价，不带成本价快照。
//
// 逐段转义是纵深防御：单元格整体只在以 = + - @ / tab / CR 开头时会被表格软件当公式执行，
// 但若下游有人按 " | " 拆列（或未来把订单项拆成多列），每段都已是转义过的，不会再开新面。
func adminOrderExportItemsText(order *orderdomain.Order, locale string) string {
	if len(order.Items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(order.Items))
	for _, item := range order.Items {
		title := resolveAdminExportLocalizedText(item.TitleJSON, locale)
		if title == "" {
			title = fmt.Sprintf("product:%d", item.ProductID)
		}
		parts = append(parts, csvescape.Text(fmt.Sprintf("%s x%d @%s", title, item.Quantity, item.UnitPrice.String())))
	}
	return strings.Join(parts, " | ")
}

// adminOrderExportFulfillmentStatus 汇总主订单与子订单的交付状态。
func adminOrderExportFulfillmentStatus(order *orderdomain.Order) string {
	statuses := make([]string, 0, 1+len(order.Children))
	if order.Fulfillment != nil && strings.TrimSpace(order.Fulfillment.Status) != "" {
		statuses = append(statuses, strings.TrimSpace(order.Fulfillment.Status))
	}
	for i := range order.Children {
		child := &order.Children[i]
		if child.Fulfillment == nil || strings.TrimSpace(child.Fulfillment.Status) == "" {
			continue
		}
		statuses = append(statuses, strings.TrimSpace(child.Fulfillment.Status))
	}
	return strings.Join(statuses, ",")
}

// adminOrderExportSecretCount 统计该订单（含子订单）已交付的卡密条数。
//
// 刻意只取「行数」这一计数：自动发货订单的 fulfillment.payload 就是卡密明文按行
// 拼接的结果，计完数即丢弃，payload 本身不进 CSV（见 adminOrderExportColumns 注释）。
func adminOrderExportSecretCount(order *orderdomain.Order) int {
	count := countAdminExportDeliveredPayloadLines(order.Fulfillment)
	for i := range order.Children {
		count += countAdminExportDeliveredPayloadLines(order.Children[i].Fulfillment)
	}
	return count
}

func countAdminExportDeliveredPayloadLines(fulfillment *fulfillmentdomain.Fulfillment) int {
	if fulfillment == nil || strings.TrimSpace(fulfillment.Payload) == "" {
		return 0
	}
	count := 0
	for _, line := range strings.Split(fulfillment.Payload, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func formatOptionalAdminExportUint(value *uint) string {
	if value == nil || *value == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(*value), 10)
}

func formatAdminExportTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func formatOptionalAdminExportTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatAdminExportTime(*value)
}

// resolveAdminExportLocalizedText 按后台当前语言取多语言文本，回落顺序与前台
// getLocalizedText 一致，避免导出的商品名和运营在页面上看到的不是同一个。
func resolveAdminExportLocalizedText(values jsonmap.JSON, locale string) string {
	if len(values) == 0 {
		return ""
	}
	for _, key := range []string{locale, "zh-CN", "zh-TW", "en-US"} {
		if value, ok := values[key]; ok {
			if text := strings.TrimSpace(fmt.Sprintf("%v", value)); text != "" && text != "<nil>" {
				return text
			}
		}
	}
	for _, value := range values {
		if text := strings.TrimSpace(fmt.Sprintf("%v", value)); text != "" && text != "<nil>" {
			return text
		}
	}
	return ""
}
