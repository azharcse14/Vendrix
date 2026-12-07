package review

import (
	"context"
	"database/sql"
	"encoding/json"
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

// visibleProduct: GET /api/products/{slug} er moto dekha gele id (7.2).
func visibleProduct(ctx context.Context, d *sql.DB, shopID int64, slug string) (id int64, err error) {
	err = d.QueryRowContext(ctx, `SELECT id FROM products p WHERE shop_id = $1 AND slug = $2 AND is_active
		AND EXISTS (SELECT 1 FROM product_variants v WHERE v.shop_id = p.shop_id AND v.product_id = p.id AND v.is_active)`,
		shopID, slug).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

func orderID(ctx context.Context, d *sql.DB, shopID int64, token string) (id int64, err error) {
	err = d.QueryRowContext(ctx, `SELECT id FROM orders WHERE shop_id = $1 AND public_token = $2`, shopID, token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

func listPublic(ctx context.Context, d *sql.DB, shopID, productID int64, page, limit int) ([]Public, int64, error) {
	var total int64
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM reviews WHERE shop_id = $1 AND product_id = $2 AND NOT is_hidden`,
		shopID, productID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := d.QueryContext(ctx, `SELECT rating, comment, reviewer_name, created_at FROM reviews
		WHERE shop_id = $1 AND product_id = $2 AND NOT is_hidden ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`,
		shopID, productID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Public
	for rows.Next() {
		var p Public
		if err := rows.Scan(&p.Rating, &p.Comment, &p.ReviewerName, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// ForOrder (8.14 item 8): delivered ba age review kora product, ek product ekbar; naam order item er snapshot.
// CanReview = ekhon POST sofol hobe (Save er niyom: review thakle 30 din, na thakle delivered item).
// 30 din er shorto lockReview er sathe ek-i; ekta bodlale duita (SQL string jora na, Rule 12).
func ForOrder(ctx context.Context, d *sql.DB, shopID, orderID int64) ([]Item, error) {
	rows, err := d.QueryContext(ctx, `SELECT v.product_id, (array_agg(i.product_name ORDER BY i.id))[1],
		reviews.rating, reviews.comment, reviews.reviewer_name, now() <= reviews.created_at + interval '30 days'
		FROM order_items i
		JOIN product_variants v ON v.shop_id = i.shop_id AND v.id = i.variant_id
		JOIN order_fulfillments f ON f.shop_id = i.shop_id AND f.id = i.fulfillment_id
		LEFT JOIN reviews ON reviews.shop_id = i.shop_id AND reviews.order_id = i.order_id AND reviews.product_id = v.product_id
		WHERE i.shop_id = $1 AND i.order_id = $2
		GROUP BY v.product_id, reviews.id
		HAVING reviews.id IS NOT NULL OR bool_or(i.status = 'active' AND f.status = 'delivered')
		ORDER BY min(i.id)`, shopID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var rating sql.NullInt64
		var comment, name sql.Null[string]
		var editable sql.NullBool
		if err := rows.Scan(&it.ProductID, &it.Name, &rating, &comment, &name, &editable); err != nil {
			return nil, err
		}
		it.CanReview = true // review nai: HAVING onujayi delivered
		if rating.Valid {
			it.CanReview = editable.Bool
			it.Review = &Review{Rating: int(rating.Int64), ReviewerName: name.V, IsEditable: editable.Bool}
			if comment.Valid {
				it.Review.Comment = &comment.V
			}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// filter: admin list er filter; invalid (zero) = shob.
type filter struct {
	id, rating sql.NullInt64
	hidden     sql.NullBool
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// adminRows: admin er row (11.9 item 1), notun age; list ar PATCH er response duitai ekhan theke.
// ponytail: total count(*) OVER () theke, tai shesh page er porer page e total 0; dorkar hole alada COUNT.
func adminRows(ctx context.Context, q querier, shopID int64, f filter, limit, offset int) (out []json.RawMessage, total int64, err error) {
	rows, err := q.QueryContext(ctx, `SELECT jsonb_build_object('id', r.id, 'product_id', r.product_id, 'product_name', p.name,
		'order_id', r.order_id, 'order_number', o.order_number, 'reviewer_name', r.reviewer_name, 'rating', r.rating,
		'comment', r.comment, 'is_hidden', r.is_hidden, 'created_at', r.created_at, 'updated_at', r.updated_at), count(*) OVER ()
		FROM reviews r
		JOIN products p ON p.shop_id = r.shop_id AND p.id = r.product_id
		JOIN orders o ON o.shop_id = r.shop_id AND o.id = r.order_id
		WHERE r.shop_id = $1 AND ($2::bigint IS NULL OR r.id = $2) AND ($3::boolean IS NULL OR r.is_hidden = $3)
		AND ($4::int IS NULL OR r.rating = $4)
		ORDER BY r.created_at DESC, r.id DESC LIMIT $5 OFFSET $6`, shopID, f.id, f.hidden, f.rating, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var row json.RawMessage
		if err := rows.Scan(&row, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func lockByID(ctx context.Context, tx *sql.Tx, shopID, id int64) (productID int64, rating int, hidden bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT product_id, rating, is_hidden FROM reviews WHERE shop_id = $1 AND id = $2 FOR UPDATE`,
		shopID, id).Scan(&productID, &rating, &hidden)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return productID, rating, hidden, err
}

// updateHidden: updated_at customer er edit er shomoy, tai ekhane bodlay na.
func updateHidden(ctx context.Context, tx *sql.Tx, shopID, id int64, hidden bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE reviews SET is_hidden = $3 WHERE shop_id = $1 AND id = $2`, shopID, id, hidden)
	return err
}
