package application

import (
	"time"

	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// ApplyWalletBalance coordinates the order allocation update with the
// wallet debit in the caller's transaction. Wallet owns account movements;
// Order owns wallet_paid_amount and online_paid_amount.
func ApplyWalletBalance(
	wallets *walletapp.Service,
	tx ordercontract.Transaction,
	order *orderdomain.Order,
	useBalance bool,
) (decimal.Decimal, error) {
	if tx == nil {
		return decimal.Zero, ErrOrderUpdateFailed
	}
	if order == nil {
		return decimal.Zero, ErrOrderNotFound
	}
	if wallets == nil {
		return decimal.Zero, walletcontract.ErrAccountNotFound
	}

	amount, err := wallets.ApplyOrderBalance(tx.Wallets(), walletcontract.OrderBalanceInput{
		OrderID:          order.ID,
		UserID:           order.UserID,
		TotalAmount:      order.TotalAmount,
		WalletPaidAmount: order.WalletPaidAmount,
		Currency:         order.Currency,
		UseBalance:       useBalance,
	})
	if err != nil {
		return decimal.Zero, err
	}
	deducted := amount.Decimal.Round(2)
	if !useBalance || order.WalletPaidAmount.Decimal.GreaterThan(decimal.Zero) || deducted.LessThanOrEqual(decimal.Zero) {
		return deducted, nil
	}

	now := time.Now()
	// 只写 wallet_paid_amount。在线部分尚未支付，不能写 online_paid_amount（那是「已付」），
	// 待付金额 = total_amount - wallet_paid_amount，由展示层按订单状态推导。
	if err := tx.Orders().UpdateFields(order.ID, map[string]interface{}{
		"wallet_paid_amount": money.FromDecimal(deducted),
		"updated_at":         now,
	}); err != nil {
		return decimal.Zero, ErrOrderUpdateFailed
	}
	order.WalletPaidAmount = money.FromDecimal(deducted)
	order.UpdatedAt = now
	return deducted, nil
}

// ReleaseWalletBalance atomically claims the order allocation before
// asking Wallet to credit it back. This prevents duplicate credits while
// keeping the aggregate write in the owning context.
func ReleaseWalletBalance(
	wallets *walletapp.Service,
	tx ordercontract.Transaction,
	order *orderdomain.Order,
	transactionType string,
	remark string,
) (decimal.Decimal, error) {
	if tx == nil {
		return decimal.Zero, ErrOrderUpdateFailed
	}
	if order == nil || order.UserID == 0 || order.WalletPaidAmount.Decimal.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, nil
	}
	if wallets == nil {
		return decimal.Zero, walletcontract.ErrAccountNotFound
	}

	claimed := false
	amount, err := wallets.ReleaseOrderBalance(
		tx.Wallets(),
		walletcontract.OrderReleaseInput{
			OrderID:          order.ID,
			UserID:           order.UserID,
			WalletPaidAmount: order.WalletPaidAmount,
			TotalAmount:      order.TotalAmount,
			Currency:         order.Currency,
			TransactionType:  transactionType,
			Remark:           remark,
		},
		func(now time.Time) (bool, error) {
			// 只清占用：退回余额后这笔「待付」重新由前端按 total - wallet 计算，
			// online_paid_amount 保持不动（未支付就不该有已付金额）。
			affected, updateErr := tx.Orders().UpdateFieldsWhereWalletPaid(order.ID, map[string]interface{}{
				"wallet_paid_amount": money.FromDecimal(decimal.Zero),
				"updated_at":         now,
			})
			if updateErr != nil {
				return false, ErrOrderUpdateFailed
			}
			claimed = affected > 0
			return claimed, nil
		},
	)
	if err != nil {
		return decimal.Zero, err
	}
	if claimed {
		order.WalletPaidAmount = money.FromDecimal(decimal.Zero)
		order.UpdatedAt = time.Now()
	}
	return amount.Decimal.Round(2), nil
}
