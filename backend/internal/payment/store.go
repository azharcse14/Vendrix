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
