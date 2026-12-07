package order

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// canPay (7.5 v1.66): /pay er shorto; view er can_pay o eta.
func canPay(method string, status Status, payStatus string, enabled []string) bool {
	return method == "sslcommerz" && status == Pending && (payStatus == "pending" || payStatus == "unpaid") &&
		slices.Contains(enabled, method)
}

// LockPayable (8.9 "Shuru" step 1): order row lock kore shorto abar dekhe, ferot order.total (poisha).
// payment package payment row ei tx e banay.
func LockPayable(ctx context.Context, tx *sql.Tx, shopID, orderID int64) (int64, error) {
	var method, payStatus string
	var status Status
	var total int64
	err := tx.QueryRowContext(ctx, `SELECT payment_method, status, payment_status, total FROM orders
		WHERE shop_id = $1 AND id = $2 FOR UPDATE`, shopID, orderID).Scan(&method, &status, &payStatus, &total)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	s, err := loadSettings(ctx, tx, shopID)
	if err != nil {
		return 0, err
	}
	if !canPay(method, status, payStatus, s.PaymentMethods) {
		return 0, ErrInvalidTransition
	}
	return total, nil
}
