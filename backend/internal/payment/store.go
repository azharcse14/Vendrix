package payment

import (
	"context"
	"database/sql"
	"errors"

	"vendrix/backend/internal/order"
)

func orderByToken(ctx context.Context, d *sql.DB, shopID int64, token string) (int64, error) {
	var id int64
	err := d.QueryRowContext(ctx, `SELECT id FROM orders WHERE shop_id = $1 AND public_token = $2`, shopID, token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, order.ErrNotFound
	}
	return id, err
}

// newPayment (8.9 "Shuru" step 1): ager initiated gulo local cancelled (reconcile_after thake, oi session gateway te
// jibonto), notun row. Order row age lock kora (lock er kram order → payment, 8.8).
func newPayment(ctx context.Context, tx *sql.Tx, shopID, orderID, amount int64, tranID string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE payments SET status = 'cancelled', updated_at = now()
		WHERE shop_id = $1 AND order_id = $2 AND status = 'initiated'`, shopID, orderID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO payments (shop_id, order_id, provider, tran_id, amount, reconcile_after)
		VALUES ($1, $2, 'sslcommerz', $3, $4, now() + interval '15 minutes')`, shopID, orderID, tranID, amount)
	return err
}

// sessionData: Session er order er ongsho. cus_email: customer → branding.email → noreply@<primary domain> (8.9).
func sessionData(ctx context.Context, tx *sql.Tx, shopID, orderID int64) (SessionRequest, error) {
	var r SessionRequest
	err := tx.QueryRowContext(ctx, `SELECT o.customer_name,
		  coalesce(nullif(o.customer_email, ''),
		    (SELECT nullif(published->'branding'->>'email', '') FROM shop_settings WHERE shop_id = o.shop_id),
		    'noreply@' || (SELECT domain FROM shop_domains WHERE shop_id = o.shop_id AND is_primary), ''),
		  o.customer_phone, o.ship_address, o.ship_district,
		  coalesce((SELECT string_agg(coalesce(nullif(i.product_name->>o.locale, ''), i.product_name->>'bn'), ', ' ORDER BY i.id)
		    FROM order_items i WHERE i.shop_id = o.shop_id AND i.order_id = o.id AND i.status <> 'removed'), '')
		FROM orders o WHERE o.shop_id = $1 AND o.id = $2`, shopID, orderID).
		Scan(&r.Name, &r.Email, &r.Phone, &r.Address, &r.City, &r.ProductName)
	return r, err
}

// payment: validation er jonno row; shop eta thekei (IPN e X-Shop-Host nai, 3.2).
type payment struct {
	id, shopID, orderID, amount int64
	status                      string
}

func paymentByTran(ctx context.Context, d *sql.DB, tranID string) (payment, error) {
	var p payment
	err := d.QueryRowContext(ctx, `SELECT id, shop_id, order_id, amount, status FROM payments
		WHERE tran_id = $1 AND provider = 'sslcommerz'`, tranID).Scan(&p.id, &p.shopID, &p.orderID, &p.amount, &p.status)
	if errors.Is(err, sql.ErrNoRows) {
		return p, order.ErrNotFound
	}
	return p, err
}

// donePage: return er redirect, https://<primary domain>[/en]/order/<public_token>/done (8.9).
func donePage(ctx context.Context, d *sql.DB, tranID string) (string, error) {
	var url string
	err := d.QueryRowContext(ctx, `SELECT 'https://' || sd.domain || CASE WHEN o.locale = 'en' THEN '/en' ELSE '' END
		  || '/order/' || o.public_token || '/done'
		FROM payments p JOIN orders o ON o.shop_id = p.shop_id AND o.id = p.order_id
		JOIN shop_domains sd ON sd.shop_id = p.shop_id AND sd.is_primary
		WHERE p.tran_id = $1 AND p.provider = 'sslcommerz'`, tranID).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", order.ErrNotFound
	}
	return url, err
}

// lockPayment (8.9 step 5): order row, tarpor payment row; false = already succeeded (kichu korar nai).
func lockPayment(ctx context.Context, tx *sql.Tx, p payment) (bool, error) {
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM orders WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		p.shopID, p.orderID); err != nil {
		return false, err
	}
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM payments WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		p.shopID, p.id).Scan(&status)
	return status != "succeeded", err
}

// failPayment: shudhu amount/currency mismatch e; reconcile_after NULL, na hole barbar alert (v1.5).
func failPayment(ctx context.Context, tx *sql.Tx, p payment, raw []byte) error {
	_, err := tx.ExecContext(ctx, `UPDATE payments SET status = 'failed', reconcile_after = NULL, raw = $3, updated_at = now()
		WHERE shop_id = $1 AND id = $2`, p.shopID, p.id, string(raw))
	return err
}

func succeedPayment(ctx context.Context, tx *sql.Tx, p payment, t Transaction, risk, storeAmount sql.NullInt64, raw []byte) error {
	_, err := tx.ExecContext(ctx, `UPDATE payments SET status = 'succeeded', val_id = $3, bank_tran_id = NULLIF($4, ''),
		risk_level = $5, store_amount = $6, raw = $7, reconcile_after = NULL, updated_at = now()
		WHERE shop_id = $1 AND id = $2`, p.shopID, p.id, string(t.ValID), string(t.BankTranID), risk, storeAmount, string(raw))
	return err
}
