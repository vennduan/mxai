package fulfillmentwiring

import (
	"errors"
	"fmt"

	auditlogapp "github.com/dujiao-next/internal/modules/auditlog/application"
	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	fulfillmentapp "github.com/dujiao-next/internal/modules/fulfillment/application"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	fulfillmenttransport "github.com/dujiao-next/internal/modules/fulfillment/transport/http"
)

// fulfillmentAccessAuditAdapter 把交付下载审计端口适配到 auditlog 模块的敏感数据访问审计服务。
// 只转发访问事实（哪一单、几行、谁、哪次请求），payload 内容绝不进入审计。
type fulfillmentAccessAuditAdapter struct {
	svc *auditlogapp.DataAccessService
}

func (a fulfillmentAccessAuditAdapter) RecordFulfillmentAccess(input fulfillmenttransport.FulfillmentAccessAudit) error {
	if a.svc == nil {
		return errors.New("fulfillment access audit: service is nil")
	}
	return a.svc.Record(auditlogapp.DataAccessRecord{
		ResourceType:     auditlogdomain.DataAccessResourceFulfillment,
		ResourceID:       input.OrderID,
		ResourceNo:       input.OrderNo,
		OperatorAdminID:  input.OperatorAdminID,
		OperatorUsername: input.OperatorUsername,
		Action:           auditlogdomain.DataAccessActionDownload,
		RecordCount:      input.RecordCount,
		RequestID:        input.RequestID,
		ClientIP:         input.ClientIP,
	})
}

type fulfillmentManualCreatorAdapter struct {
	svc *fulfillmentapp.Service
}

func (a fulfillmentManualCreatorAdapter) CreateManual(input fulfillmenttransport.CreateManualInput) (*fulfillmentdomain.Fulfillment, error) {
	res, err := a.svc.CreateManual(fulfillmentapp.CreateManualInput{
		OrderID:      input.OrderID,
		AdminID:      input.AdminID,
		Payload:      input.Payload,
		DeliveryData: input.DeliveryData,
	})
	return res, mapFulfillmentTransportError(err)
}

type fulfillmentAdminOrderAdapter struct {
	orders *orderapp.OrderService
}

func (a fulfillmentAdminOrderAdapter) GetOrderForAdmin(orderID uint) (*orderdomain.Order, error) {
	order, err := a.orders.GetOrderForAdmin(orderID)
	return order, mapFulfillmentTransportError(err)
}

func mapFulfillmentTransportError(err error) error {
	if err == nil {
		return nil
	}
	for _, mapping := range []struct {
		source error
		target error
	}{
		{fulfillmentapp.ErrFulfillmentExists, fulfillmenttransport.ErrFulfillmentExists},
		{fulfillmentapp.ErrFulfillmentInvalid, fulfillmenttransport.ErrFulfillmentInvalid},
		{fulfillmentapp.ErrOrderStatusInvalid, fulfillmenttransport.ErrOrderStatusInvalid},
		{fulfillmentapp.ErrOrderNotFound, fulfillmenttransport.ErrOrderNotFound},
	} {
		if errors.Is(err, mapping.source) {
			return fmt.Errorf("%w: %v", mapping.target, err)
		}
	}
	return err
}
