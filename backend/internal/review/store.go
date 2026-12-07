package review

import (
	"context"
	"database/sql"
	"errors"
)

// Lock er kram (8.14 item 10): order (FOR SHARE) → review (FOR UPDATE) → product. Order bodlano code age order
// FOR UPDATE kore, tai return er sathe race nai.
func lockOrder(ctx context.Context, tx *sql.Tx, shopID int64, token string) (id int64, userID sql.NullInt64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id, user_id FROM orders WHERE shop_id = $1 AND public_token = $2 FOR SHARE`,
		shopID, token).Scan(&id, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, userID, err
}

type row struct {
	id               int64
	rating           int
	hidden, editable bool
}

func lockReview(ctx context.Context, tx *sql.Tx, shopID, orderID, productID int64) (r row, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id, rating, is_hidden, now() <= created_at + interval '30 days' FROM reviews
		WHERE shop_id = $1 AND order_id = $2 AND product_id = $3 FOR UPDATE`, shopID, orderID, productID).
		Scan(&r.id, &r.rating, &r.hidden, &r.editable)
	return r, err
}

// orderProduct: order er active item e product; delivered item thakle sheta age, tar vendor (Rule 13).
func orderProduct(ctx context.Context, tx *sql.Tx, shopID, orderID, productID int64) (vendorID int64, delivered bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT i.vendor_id, f.status = 'delivered'
		FROM order_items i
		JOIN product_variants v ON v.shop_id = i.shop_id AND v.id = i.variant_id
		JOIN order_fulfillments f ON f.shop_id = i.shop_id AND f.id = i.fulfillment_id
		WHERE i.shop_id = $1 AND i.order_id = $2 AND v.product_id = $3 AND i.status = 'active'
		ORDER BY 2 DESC, i.id LIMIT 1`, shopID, orderID, productID).Scan(&vendorID, &delivered)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return vendorID, delivered, err
}

// insert: false = (order_id, product_id) er row ager thekei ache.
func insert(ctx context.Context, tx *sql.Tx, shopID, orderID, productID, vendorID int64, userID sql.NullInt64, rv Review) (bool, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO reviews (shop_id, order_id, product_id, vendor_id, user_id, reviewer_name, rating, comment)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (order_id, product_id) DO NOTHING`,
		shopID, orderID, productID, vendorID, userID, rv.ReviewerName, rv.Rating, rv.Comment)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func update(ctx context.Context, tx *sql.Tx, shopID, id int64, rv Review) error {
	_, err := tx.ExecContext(ctx, `UPDATE reviews SET rating = $3, comment = $4, reviewer_name = $5, updated_at = now()
		WHERE shop_id = $1 AND id = $2`, shopID, id, rv.Rating, rv.Comment, rv.ReviewerName)
	return err
}

// addRating: product er updated_at bodlay na (8.14 item 10).
func addRating(ctx context.Context, tx *sql.Tx, shopID, productID int64, sum, count int) error {
	_, err := tx.ExecContext(ctx, `UPDATE products SET rating_sum = rating_sum + $3, review_count = review_count + $4
		WHERE shop_id = $1 AND id = $2`, shopID, productID, sum, count)
	return err
}
