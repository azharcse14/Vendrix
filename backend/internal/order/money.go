package order

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"vendrix/backend/internal/jobs"
)

// Refund, payment_status ar taka-r list (7.7 v1.66, 8.8 v1.66): HTTP internal/payment e.

// Querier: *sql.DB ba *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// ValidCarrier: shipments ar cod_settlements er carrier (11.7 item 5).
func ValidCarrier(c string) bool { return slices.Contains(carriers, c) }

// refundLeft: order er aro koto ferot deoya jay = duplicate chhara succeeded payment + delivered cod_amount −
// refund (failed bad); duplicate payment ar tar refund ei hishab er baire. Caller order lock dhore ache.
func refundLeft(ctx context.Context, tx *sql.Tx, shopID, orderID int64) (int64, error) {
	var left int64
	err := tx.QueryRowContext(ctx, `SELECT (SELECT COALESCE(sum(p.amount), 0) FROM payments p
			WHERE p.shop_id = $1 AND p.order_id = $2 AND p.status = 'succeeded' AND NOT EXISTS (SELECT 1 FROM refunds d
				WHERE d.shop_id = $1 AND d.order_id = $2 AND d.payment_id = p.id AND d.kind = 'duplicate'))
		+ (SELECT COALESCE(sum(cod_amount), 0) FROM shipments WHERE shop_id = $1 AND order_id = $2 AND status = 'delivered')
		- (SELECT COALESCE(sum(amount), 0) FROM refunds
			WHERE shop_id = $1 AND order_id = $2 AND status <> 'failed' AND kind <> 'duplicate')`, shopID, orderID).Scan(&left)
	return left, err
}

// addRefund: pending row. payment 0 = order er nijer (duplicate na emon) shesh succeeded payment, COD te NULL.
func addRefund(ctx context.Context, tx *sql.Tx, shopID, orderID, fid, payment, amount int64, method, kind, reason string, staffID int64) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO refunds (shop_id, order_id, fulfillment_id, payment_id, amount, method, kind, reason, staff_id)
		VALUES ($1, $2, NULLIF($3::bigint, 0), COALESCE(NULLIF($4::bigint, 0), (SELECT max(p.id) FROM payments p
				WHERE p.shop_id = $1 AND p.order_id = $2 AND p.status = 'succeeded' AND NOT EXISTS (SELECT 1 FROM refunds d
					WHERE d.shop_id = $1 AND d.order_id = $2 AND d.payment_id = p.id AND d.kind = 'duplicate'))),
			$5, $6, $7, $8, NULLIF($9::bigint, 0)) RETURNING id`,
		shopID, orderID, fid, payment, amount, method, kind, reason, staffID).Scan(&id)
	return id, err
}

// RefundIn: admin er hate lekha refund (POST /orders/{id}/refunds). Lekha (reason) caller jachai kore.
type RefundIn struct {
	Amount        int64  `json:"amount"`
	Method        string `json:"method"`
	Reason        string `json:"reason"`
	FulfillmentID *int64 `json:"fulfillment_id"`
	PaymentID     *int64 `json:"payment_id"`
}

// CreateRefund: kind manual; payment_id duplicate payment hole duplicate, shima oi payment er amount. Online e
// method payment er, COD te hate dewar madhyom.
func CreateRefund(ctx context.Context, tx *sql.Tx, shopID, orderID, staffID int64, in RefundIn) (id int64, kind string, err error) {
	var method string
	err = tx.QueryRowContext(ctx, `SELECT payment_method FROM orders WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		shopID, orderID).Scan(&method)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	if method == "cod" && !slices.Contains([]string{"cash", "bank_transfer", "bkash", "nagad"}, in.Method) ||
		method != "cod" && in.Method != method {
		return 0, "", FieldError("method")
	}
	var fid, pid int64
	if in.FulfillmentID != nil {
		fid = *in.FulfillmentID
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM order_fulfillments WHERE shop_id = $1 AND order_id = $2 AND id = $3)`,
			shopID, orderID, fid).Scan(&ok); err != nil || !ok {
			if err == nil {
				err = FieldError("fulfillment_id")
			}
			return 0, "", err
		}
	}
	kind = "manual"
	var left int64
	if in.PaymentID != nil {
		pid = *in.PaymentID
		var duplicate bool
		var dupLeft int64
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM refunds WHERE shop_id = $1 AND order_id = $2 AND payment_id = p.id
				AND kind = 'duplicate'), p.amount - (SELECT COALESCE(sum(amount), 0) FROM refunds WHERE shop_id = $1 AND order_id = $2
				AND payment_id = p.id AND kind = 'duplicate' AND status <> 'failed')
			FROM payments p WHERE p.shop_id = $1 AND p.order_id = $2 AND p.id = $3 AND p.status = 'succeeded'`,
			shopID, orderID, pid).Scan(&duplicate, &dupLeft)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", FieldError("payment_id")
		}
		if err != nil {
			return 0, "", err
		}
		if duplicate {
			kind, left = "duplicate", dupLeft
		}
	}
	if kind == "manual" {
		if left, err = refundLeft(ctx, tx, shopID, orderID); err != nil {
			return 0, "", err
		}
	}
	if in.Amount <= 0 || in.Amount > left {
		return 0, "", FieldError("amount")
	}
	id, err = addRefund(ctx, tx, shopID, orderID, fid, pid, in.Amount, in.Method, kind, in.Reason, staffID)
	return id, kind, err
}

// refundPayload: sms.refund (8.16 v1.66); poriman refund row theke.
type refundPayload struct {
	OrderID  int64 `json:"order_id"`
	RefundID int64 `json:"refund_id"`
}

// FinishRefund: pending → done|failed ekbar-i (order lock er bhetore refund row abar dekha). done e cash chhara
// provider_ref lagbe, payment_status (8.8 v1.66 item 4) ar sms.refund.
func FinishRefund(ctx context.Context, tx *sql.Tx, shopID, refundID int64, status, providerRef string) (orderID, amount int64, err error) {
	// order → refund (8.8 er lock er kram)
	err = tx.QueryRowContext(ctx, `SELECT o.id FROM orders o JOIN refunds r ON r.shop_id = o.shop_id AND r.order_id = o.id
		WHERE r.shop_id = $1 AND r.id = $2 FOR UPDATE OF o`, shopID, refundID).Scan(&orderID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrNotFound
	}
	if err != nil {
		return 0, 0, err
	}
	var from, method string
	if err := tx.QueryRowContext(ctx, `SELECT status, method, amount FROM refunds WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		shopID, refundID).Scan(&from, &method, &amount); err != nil {
		return 0, 0, err
	}
	if from != "pending" {
		return 0, 0, ErrInvalidTransition
	}
	if status == "done" && method != "cash" && providerRef == "" {
		return 0, 0, FieldError("provider_ref")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refunds SET status = $3::text, provider_ref = COALESCE(NULLIF($4, ''), provider_ref),
		done_at = CASE WHEN $3::text = 'done' THEN now() END WHERE shop_id = $1 AND id = $2`, shopID, refundID, status, providerRef); err != nil {
		return 0, 0, err
	}
	if status != "done" {
		return orderID, amount, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE orders SET payment_status = CASE WHEN x.done = 0 THEN 'paid'
			WHEN x.done < x.paid THEN 'partially_refunded' ELSE 'refunded' END
		FROM (SELECT (SELECT COALESCE(sum(amount), 0) FROM refunds
				WHERE shop_id = $1 AND order_id = $2 AND status = 'done' AND kind <> 'duplicate') done,
			(SELECT COALESCE(sum(p.amount), 0) FROM payments p
				WHERE p.shop_id = $1 AND p.order_id = $2 AND p.status = 'succeeded' AND NOT EXISTS (SELECT 1 FROM refunds d
					WHERE d.shop_id = $1 AND d.order_id = $2 AND d.payment_id = p.id AND d.kind = 'duplicate'))
			+ (SELECT COALESCE(sum(cod_amount), 0) FROM shipments WHERE shop_id = $1 AND order_id = $2 AND status = 'delivered') paid) x
		WHERE orders.shop_id = $1 AND orders.id = $2 AND orders.payment_status IN ('paid', 'partially_refunded', 'refunded')`,
		shopID, orderID); err != nil {
		return 0, 0, err
	}
	return orderID, amount, jobs.Enqueue(ctx, tx, jobs.New{ShopID: shopID, Kind: "sms.refund", Payload: refundPayload{orderID, refundID},
		DedupeKey: fmt.Sprintf("sms.refund:%d", refundID)})
}

// RefundRows (GET /refunds, order detail): pending age (purono theke), baki notun age. 0/"" = filter ba limit na.
func RefundRows(ctx context.Context, q Querier, shopID, orderID, id int64, status string, limit, offset int) ([]json.RawMessage, int64, error) {
	return JSONRows(q.QueryContext(ctx, `SELECT jsonb_build_object('id', r.id, 'order_id', r.order_id, 'order_number', o.order_number,
			'fulfillment_id', r.fulfillment_id, 'payment_id', r.payment_id, 'amount', r.amount, 'method', r.method, 'kind', r.kind,
			'status', r.status, 'reason', r.reason, 'provider_ref', r.provider_ref, 'created_at', r.created_at), count(*) OVER ()
		FROM refunds r JOIN orders o ON o.shop_id = r.shop_id AND o.id = r.order_id
		WHERE r.shop_id = $1 AND ($2::bigint = 0 OR r.order_id = $2) AND ($3::bigint = 0 OR r.id = $3) AND ($4::text = '' OR r.status = $4)
		ORDER BY r.status <> 'pending', CASE WHEN r.status = 'pending' THEN r.id END, r.id DESC
		LIMIT NULLIF($5::int, 0) OFFSET $6`, shopID, orderID, id, status, limit, offset))
}

// PaymentRows (GET /payments: succeeded; order detail: oi order er shob attempt), notun age. raw, val_id na.
func PaymentRows(ctx context.Context, q Querier, shopID, orderID int64, status string, unsettled bool, limit, offset int) ([]json.RawMessage, int64, error) {
	return JSONRows(q.QueryContext(ctx, `SELECT jsonb_build_object('id', p.id, 'order_id', p.order_id, 'order_number', o.order_number,
			'tran_id', p.tran_id, 'bank_tran_id', p.bank_tran_id, 'status', p.status, 'amount', p.amount, 'store_amount', p.store_amount,
			'risk_level', p.risk_level, 'created_at', p.created_at, 'settled_at', p.settled_at, 'settlement_ref', p.settlement_ref),
			count(*) OVER ()
		FROM payments p JOIN orders o ON o.shop_id = p.shop_id AND o.id = p.order_id
		WHERE p.shop_id = $1 AND ($2::bigint = 0 OR p.order_id = $2) AND ($3::text = '' OR p.status = $3)
		  AND (NOT $4::boolean OR p.settled_at IS NULL)
		ORDER BY p.id DESC LIMIT NULLIF($5::int, 0) OFFSET $6`, shopID, orderID, status, unsettled, limit, offset))
}

// JSONRows: (jsonb, count(*) OVER ()) er list; items khali holeo [] (null na).
func JSONRows(r *sql.Rows, err error) ([]json.RawMessage, int64, error) {
	if err != nil {
		return nil, 0, err
	}
	defer r.Close()
	out := []json.RawMessage{}
	var total int64
	for r.Next() {
		var v json.RawMessage
		if err := r.Scan(&v, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, r.Err()
}

// ShipmentRow: admin order detail e parcel (11.4, 7.7 v1.66).
type ShipmentRow struct {
	FulfillmentID int64   `json:"fulfillment_id"`
	Carrier       string  `json:"carrier"`
	TrackingCode  *string `json:"tracking_code"`
	Status        string  `json:"status"`
	CODAmount     int64   `json:"cod_amount"`
}

// moneyDetail (7.7 v1.66): shop er shob staff e payment_risk ar shipments; owner/admin e payments, refunds o.
// Vendor role e caller dake na.
func moneyDetail(ctx context.Context, d *sql.DB, shopID int64, role string, o *OrderDetail) error {
	var risk bool
	if err := d.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payments WHERE shop_id = $1 AND order_id = $2
		AND status = 'succeeded' AND risk_level = 1)`, shopID, o.ID).Scan(&risk); err != nil {
		return err
	}
	o.PaymentRisk = &risk
	rows, err := d.QueryContext(ctx, `SELECT fulfillment_id, carrier, tracking_code, status, cod_amount FROM shipments
		WHERE shop_id = $1 AND order_id = $2 ORDER BY id`, shopID, o.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []ShipmentRow{}
	for rows.Next() {
		var s ShipmentRow
		if err := rows.Scan(&s.FulfillmentID, &s.Carrier, &s.TrackingCode, &s.Status, &s.CODAmount); err != nil {
			return err
		}
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	o.Shipments = &list
	if role != "owner" && role != "admin" {
		return nil
	}
	payments, _, err := PaymentRows(ctx, d, shopID, o.ID, "", false, 0, 0)
	if err != nil {
		return err
	}
	refunds, _, err := RefundRows(ctx, d, shopID, o.ID, 0, "", 0, 0)
	if err != nil {
		return err
	}
	o.Payments, o.Refunds = &payments, &refunds
	return nil
}
