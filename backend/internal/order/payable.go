package order

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"vendrix/backend/internal/jobs"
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

// CancelUnpaid (order.auto_cancel_unpaid, 8.9): lock er por-o pending, online ar unpaid hole cancel (system). Paid
// (risk hold o), confirm ba cancel hoye gele kichu na.
func CancelUnpaid(ctx context.Context, tx *sql.Tx, shopID, orderID int64) error {
	o, err := lockOrder(ctx, tx, shopID, orderID)
	if err != nil {
		return err
	}
	if o.status != Pending || o.method == "cod" || (o.payStatus != "pending" && o.payStatus != "unpaid") {
		return nil
	}
	return transitionOrder(ctx, tx, shopID, o, Cancelled, By{Actor: System}, "auto_cancel_unpaid")
}

// PaymentOutcome: validated taka order e ki korlo (8.9 "Validation" step 5–7).
type PaymentOutcome string

const (
	PaymentPaid      PaymentOutcome = "paid"         // paid, confirmed
	PaymentHeld      PaymentOutcome = "risk review"  // paid, staff review porjonto pending
	PaymentLate      PaymentOutcome = "late_payment" // cancel er por taka: refund pending
	PaymentDuplicate PaymentOutcome = "duplicate"    // age-i paid: ei payment er puro refund pending
)

// paidPayload: sms.paid (8.16 v1.66); poriman payment row theke.
type paidPayload struct {
	OrderID   int64 `json:"order_id"`
	PaymentID int64 `json:"payment_id"`
}

// PaymentReceived: payment package payment row succeeded korar por ek-i tx e (order lock age neya). Check er kram
// duplicate → late → paid: cancel hoya paid order er ditiyo taka-o duplicate.
func PaymentReceived(ctx context.Context, tx *sql.Tx, shopID, orderID, paymentID, amount int64, hold bool) (PaymentOutcome, error) {
	o, err := lockOrder(ctx, tx, shopID, orderID)
	if err != nil {
		return "", err
	}
	if isPaid(o.payStatus) || o.payStatus == "refunded" {
		_, err := tx.ExecContext(ctx, `INSERT INTO refunds (shop_id, order_id, payment_id, amount, method, kind, reason)
			VALUES ($1, $2, $3, $4, $5, 'duplicate', 'duplicate')`, shopID, orderID, paymentID, amount, o.method)
		return PaymentDuplicate, err
	}
	// status er age (orders_online_paid_check)
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET payment_status = 'paid' WHERE shop_id = $1 AND id = $2`,
		shopID, orderID); err != nil {
		return "", err
	}
	o.payStatus = "paid"
	if o.status == Cancelled {
		return PaymentLate, insertRefund(ctx, tx, shopID, o, 0, amount, "late_payment", "late_payment")
	}
	if err := jobs.Enqueue(ctx, tx, jobs.New{ShopID: shopID, Kind: "sms.paid", Payload: paidPayload{orderID, paymentID},
		DedupeKey: fmt.Sprintf("sms.paid:%d", paymentID)}); err != nil {
		return "", err
	}
	if hold {
		return PaymentHeld, nil
	}
	return PaymentPaid, transitionOrder(ctx, tx, shopID, o, Confirmed, By{Actor: System}, "")
}
