package privacy

import (
	"context"
	"database/sql"
	"fmt"

	"vendrix/backend/internal/auth"
)

// blockedError: shesh na howa order ba pending refund (409 invalid_transition + details).
type blockedError struct{ orders, refunds int }

func (e blockedError) Error() string {
	return fmt.Sprintf("privacy: %d open order, %d pending refund", e.orders, e.refunds)
}

// anonymize (11.10 item 5): caller er tx e, user row lock er pore; protiti statement shop_id + oi user (OTP e
// tar phone). Order, complaint, request er phone, blocked phone ar audit thake (hishab ar ain; Rule 8).
func anonymize(ctx context.Context, tx *sql.Tx, shopID, userID int64, phone string) error {
	// age guest order jora, jate porer OTP login e notun account eta na pay (8.2 step 5); 409 e rollback
	if err := auth.LinkGuestOrders(ctx, tx, shopID, userID, phone); err != nil {
		return err
	}
	var b blockedError
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM orders o WHERE o.shop_id = $1 AND o.user_id = $2 AND o.status <> 'cancelled'
			AND EXISTS (SELECT 1 FROM order_fulfillments f WHERE f.shop_id = o.shop_id AND f.order_id = o.id
				AND f.status IN ('open', 'packed', 'shipped'))),
		(SELECT count(*) FROM refunds r JOIN orders o ON o.shop_id = r.shop_id AND o.id = r.order_id
			WHERE o.shop_id = $1 AND o.user_id = $2 AND r.status = 'pending')`, shopID, userID).Scan(&b.orders, &b.refunds); err != nil {
		return err
	}
	if b != (blockedError{}) {
		return b
	}
	for _, q := range []string{
		`DELETE FROM addresses WHERE shop_id = $1 AND user_id = $2`,
		`DELETE FROM wishlists WHERE shop_id = $1 AND user_id = $2`,
		`DELETE FROM carts WHERE shop_id = $1 AND user_id = $2`, // cart_items cascade
		`UPDATE sessions SET revoked_at = now() WHERE shop_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		`UPDATE reviews SET reviewer_name = 'Deleted user' WHERE shop_id = $1
			AND (user_id = $2 OR order_id IN (SELECT id FROM orders WHERE shop_id = $1 AND user_id = $2))`,
		`UPDATE privacy_requests SET status = 'rejected', done_at = now() WHERE shop_id = $1 AND user_id = $2 AND status = 'pending'`,
		`UPDATE users SET phone = NULL, name = NULL, email = NULL, deleted_at = now() WHERE shop_id = $1 AND id = $2`,
	} {
		if _, err := tx.ExecContext(ctx, q, shopID, userID); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM otp_codes WHERE shop_id = $1 AND phone = $2`, shopID, phone)
	return err
}
